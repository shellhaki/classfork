package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
)

var ErrBusy = errors.New("this machine or class is already changing")

type Service struct {
	ctx      context.Context
	db       *sql.DB
	machines machines.Machines
	hub      *Hub
	changed  func(classID string)
	mu       sync.Mutex
	classes  map[string]bool
	working  map[string]string
	jobs     sync.WaitGroup
}

func NewService(ctx context.Context, db *sql.DB, m machines.Machines, hub *Hub,
	changed func(string)) *Service {
	return &Service{ctx: ctx, db: db, machines: m, hub: hub, changed: changed,
		classes: map[string]bool{}, working: map[string]string{}}
}

type machine struct {
	id, classID, kind string
	ref               machines.Ref
}

func (s *Service) find(where string, args ...any) ([]machine, error) {
	rows, err := s.db.Query(`SELECT id, class_id, kind, vx_machine, vx_network
        FROM machines WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []machine
	for rows.Next() {
		var m machine
		if err := rows.Scan(&m.id, &m.classID, &m.kind, &m.ref.Machine, &m.ref.Network); err != nil {
			return nil, err
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

func (s *Service) one(id string) (machine, error) {
	found, err := s.find("id = ?", id)
	if err == nil && len(found) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return machine{}, err
	}
	return found[0], nil
}

func (s *Service) point(classID string) (p machines.PointRef, err error) {
	err = s.db.QueryRow("SELECT point FROM classes WHERE id = ?", classID).Scan(&p.Point)
	return p, err
}

func (s *Service) claim(m machine) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.classes[m.classID] || s.working[m.id] != "" {
		return false
	}
	s.working[m.id] = m.classID
	return true
}

func (s *Service) release(m machine) {
	s.mu.Lock()
	delete(s.working, m.id)
	s.mu.Unlock()
}

func (s *Service) replace(m machine, state string,
	provision func(context.Context) (machines.Ref, error)) bool {
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()
	if !s.save(m, "UPDATE machines SET state = ?, problem=NULL WHERE id = ?", state, m.id) {
		return false
	}
	s.hub.Replacing(m.id)
	started := time.Now()
	next, err := provision(ctx)
	if next.Machine == "" && m.ref.Machine != "" && errors.Is(err, context.Canceled) {
		return s.save(m, "UPDATE machines SET state='live' WHERE id=?", m.id)
	}
	if err != nil {
		log.Printf("%s %s: %T", state, m.id, err)
	}
	s.hub.Drop(m.id)
	if next.Machine != "" {
		return s.save(m, `UPDATE machines SET state = 'live', problem = NULL, stuck_since=NULL, fork_ms = ?,
            vx_machine = ?, vx_network = ? WHERE id = ?`,
			time.Since(started).Milliseconds(), next.Machine, next.Network, m.id)
	}
	if m.ref.Machine != "" && (state == "resetting" || m.kind == "teacher") {
		// The old machine is removed only after a new one works, so it is still
		// there with all its work. No fork time tells the web that this failed.
		return s.save(m, "UPDATE machines SET state='live', fork_ms=NULL WHERE id=?", m.id)
	}
	return s.save(m, "UPDATE machines SET state = 'error', problem = ? WHERE id = ?",
		"This machine could not be started. Press Reset to try again.", m.id)
}

func (s *Service) save(m machine, query string, args ...any) bool {
	if _, err := s.db.Exec(query, args...); err != nil {
		log.Printf("save %s: %T", m.id, err)
		return false
	}
	s.changed(m.classID)
	return true
}

func (s *Service) give(m machine, state string, from machines.PointRef) bool {
	return s.replace(m, state, func(ctx context.Context) (machines.Ref, error) {
		if m.ref.Machine == "" {
			return s.machines.ForkStudent(ctx, from, m.id)
		}
		return s.machines.ResetStudent(ctx, m.ref, from, m.id)
	})
}

func (s *Service) StartTeacher(id string) error {
	return s.change(id, func(m machine) {
		s.replace(m, "forking", func(ctx context.Context) (machines.Ref, error) {
			next, err := s.machines.StartTeacher(ctx, m.id)
			if err == nil && m.ref.Machine != "" {
				err = s.machines.RemoveMachine(ctx, m.ref)
			}
			return next, err
		})
	})
}

func (s *Service) StartStudent(id, state string) error {
	return s.change(id, func(m machine) {
		if state == "forking" {
			var waiting bool
			if err := s.db.QueryRow("SELECT state='waiting' FROM machines WHERE id=?", m.id).Scan(&waiting); err != nil || !waiting {
				return
			}
		}
		if from, err := s.point(m.classID); err != nil {
			log.Printf("point of %s: %v", m.classID, err)
		} else if from.Point != "" {
			s.give(m, state, from)
		}
	})
}

func (s *Service) copyStudent(source machine) (MachineView, error) {
	var v MachineView
	if !s.claim(source) {
		return v, ErrBusy
	}
	deferRelease := true
	defer func() {
		if deferRelease {
			s.release(source)
		}
	}()
	current, _, err := s.student(source.id)
	if err != nil {
		return v, err
	}
	if current.Machine.State != "live" {
		return v, ErrBusy
	}
	source, err = s.one(source.id)
	if err != nil {
		return v, err
	}
	v = MachineView{ID: rand.Text(), Owner: current.Name, Kind: "debug", State: "forking", DebugOf: &source.id}
	copy := machine{id: v.ID, classID: source.classID, kind: "debug"}
	if !s.claim(copy) {
		return v, ErrBusy
	}
	made, err := s.db.Exec(`INSERT INTO machines(id,class_id,kind,owner,state,debug_of) SELECT ?,?,'debug',?,'forking',?
        WHERE (SELECT count(*) FROM machines WHERE kind='debug') < ?`, v.ID, source.classID, v.Owner, source.id, maxCopies)
	if err == nil {
		if n, _ := made.RowsAffected(); n == 0 {
			err = failure{503, "no-room", "The server has no room for another copy. Remove one you are done with."}
		}
	}
	if err != nil {
		s.release(copy)
		return v, err
	}
	deferRelease = false
	s.jobs.Go(func() {
		defer s.release(source)
		defer s.release(copy)
		s.replace(copy, "forking", func(ctx context.Context) (machines.Ref, error) {
			return s.machines.ForkForTeacher(ctx, source.ref, copy.id)
		})
	})
	return v, nil
}

func (s *Service) removeDebug(m machine) error {
	return s.change(m.id, func(m machine) {
		ctx, cancel := context.WithTimeout(s.ctx, time.Minute)
		defer cancel()
		if !s.save(m, "UPDATE machines SET state='resetting' WHERE id=?", m.id) {
			return
		}
		s.hub.Drop(m.id)
		if m.ref.Machine != "" && s.machines.RemoveMachine(ctx, m.ref) != nil {
			s.save(m, "UPDATE machines SET state='error', problem='Could not remove copy. Try again.' WHERE id=?", m.id)
			return
		}
		s.save(m, "DELETE FROM machines WHERE id=?", m.id)
	})
}

// EndClass removes the class with all its machines. Everybody is signed out of
// it at once, and the machines go in the background.
func (s *Service) EndClass(classID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	busy := s.classes[classID]
	for _, class := range s.working {
		busy = busy || class == classID
	}
	if busy {
		return ErrBusy
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{
		"DELETE FROM sessions WHERE role='student' AND machine_id IN (SELECT id FROM machines WHERE class_id=?)",
		"DELETE FROM teaching WHERE class_id=?",
		"UPDATE classes SET ending='yes', teacher_key='' WHERE id=?",
	} {
		if _, err := tx.Exec(query, classID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.classes[classID] = true
	s.jobs.Go(func() {
		defer s.changed(classID)
		if err := s.clear(classID); err != nil {
			// EndOld tries again.
			log.Printf("end class %s: %T", classID, err)
		}
		s.mu.Lock()
		delete(s.classes, classID)
		s.mu.Unlock()
	})
	return nil
}

func (s *Service) clear(classID string) error {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()
	all, err := s.find("class_id = ?", classID)
	if err != nil {
		return err
	}
	var group sync.WaitGroup
	failed := make([]error, len(all))
	slots := make(chan struct{}, 5)
	for i, m := range all {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			s.hub.Drop(m.id)
			if m.ref.Machine == "" {
				return
			}
			if failed[i] = s.machines.RemoveMachine(ctx, m.ref); failed[i] == nil {
				_, failed[i] = s.db.Exec("UPDATE machines SET vx_machine='', vx_network='' WHERE id=?", m.id)
			}
		})
	}
	group.Wait()
	if err := errors.Join(failed...); err != nil {
		return err
	}
	point, err := s.point(classID)
	if err != nil {
		return err
	}
	if point.Point != "" {
		if err := s.machines.RemovePoint(ctx, point); err != nil {
			return err
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{"DELETE FROM machines WHERE class_id=?", "DELETE FROM classes WHERE id=?"} {
		if _, err := tx.Exec(query, classID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const (
	idleLimit = time.Hour // nobody has the class open
	ageLimit  = day       // as long as a sign-in lasts
	maxCopies = 3
)

// EndOld ends the classes that nobody ended: anyone may create one, and each
// holds room that others need.
func (s *Service) EndOld(open map[string]bool, at time.Time) {
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	for id := range open {
		if _, err := s.db.Exec("UPDATE classes SET seen_at=? WHERE id=?", stamp(at), id); err != nil {
			log.Printf("seen class %s: %T", id, err)
			return
		}
	}
	rows, err := s.db.Query(`SELECT id FROM classes WHERE ending <> '' OR created_at < ?
        OR max(created_at, seen_at) < ?`, stamp(at.Add(-ageLimit)), stamp(at.Add(-idleLimit)))
	if err != nil {
		log.Printf("old classes: %T", err)
		return
	}
	var old []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			old = append(old, id)
		}
	}
	rows.Close()
	for _, id := range old {
		if err := s.EndClass(id); err != nil && !errors.Is(err, ErrBusy) {
			log.Printf("end old class %s: %T", id, err)
		}
	}
	if _, err := s.db.Exec("DELETE FROM sessions WHERE expires_at < ?", at.Unix()); err != nil {
		log.Printf("old sessions: %T", err)
	}
}

func (s *Service) change(id string, work func(machine)) error {
	m, err := s.one(id)
	if err != nil {
		return err
	}
	if !s.claim(m) {
		return ErrBusy
	}
	if m, err = s.one(id); err != nil {
		s.release(machine{id: id})
		return err
	}
	s.jobs.Go(func() {
		defer s.release(m)
		work(m)
	})
	return nil
}

func (s *Service) Forking(classID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.classes[classID]
}

func (s *Service) ForkClass(classID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	teachers, err := s.find("class_id = ? AND kind = 'teacher' AND state = 'live'", classID)
	if err != nil {
		return err
	}
	busy := len(teachers) == 0 || s.classes[classID]
	for _, class := range s.working {
		busy = busy || class == classID
	}
	if busy {
		return ErrBusy
	}
	s.classes[classID] = true
	s.jobs.Go(func() {
		defer s.changed(classID)
		if err := s.forkAll(classID, teachers[0]); err != nil {
			log.Printf("fork class %s: %T", classID, err)
			s.mu.Lock()
			delete(s.classes, classID)
			s.mu.Unlock()
		}
	})
	return nil
}

var errBatchWrite = errors.New("could not persist class fork")

func (s *Service) forkAll(classID string, teacher machine) error {
	s.changed(classID)
	before, err := s.point(classID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()
	from, captureErr := s.machines.CaptureLesson(ctx, teacher.ref)
	if captureErr == nil {
		if from.Point == "" {
			return errors.New("empty lesson point")
		}
		_, captureErr = s.db.Exec("UPDATE classes SET point = ? WHERE id = ?", from.Point, classID)
		if captureErr != nil {
			current, checkErr := s.point(classID)
			if checkErr != nil || current != before {
				return captureErr
			}
			if from != before {
				clean, stop := context.WithTimeout(context.WithoutCancel(s.ctx), 30*time.Second)
				cleanupErr := s.machines.RemovePoint(clean, from)
				stop()
				if cleanupErr != nil {
					log.Printf("unused point for class %s was left: %T", classID, cleanupErr)
				}
			}
		}
	}
	const waiting = "class_id=? AND kind='student' AND state='waiting'"
	filter := "class_id=? AND kind='student'"
	if captureErr != nil {
		if before.Point == "" || s.ctx.Err() != nil {
			return captureErr
		}
		log.Printf("lesson update failed for class %s (%T), using prior point for new arrivals", classID, captureErr)
		from = before
		filter = waiting
	}
	students, err := s.find(filter, classID)
	for {
		if err != nil {
			return err
		}
		var group sync.WaitGroup
		var writeFailed atomic.Bool
		slots := make(chan struct{}, 5)
		for _, m := range students {
			slots <- struct{}{}
			if writeFailed.Load() || s.ctx.Err() != nil {
				<-slots
				break
			}
			group.Go(func() {
				defer func() { <-slots }()
				if !s.give(m, "forking", from) {
					writeFailed.Store(true)
				}
			})
		}
		group.Wait()
		if writeFailed.Load() {
			return errBatchWrite
		}
		if err := s.ctx.Err(); err != nil {
			return err
		}
		s.mu.Lock()
		students, err = s.find(waiting, classID)
		if err == nil && len(students) == 0 {
			delete(s.classes, classID)
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()
	}
	if before.Point != "" && before.Point != from.Point {
		clean, cancel := context.WithTimeout(s.ctx, time.Minute)
		defer cancel()
		if err := s.machines.RemovePoint(clean, before); err != nil {
			log.Printf("old point for class %s was left: %T", classID, err)
		}
	}
	return nil
}

func (s *Service) Recover() error {
	existing, err := s.find("vx_machine != ''")
	if err != nil {
		return err
	}
	fake, isFake := s.machines.(*Fake)
	for _, m := range existing {
		if strings.HasPrefix(m.ref.Machine, "fake-") != isFake {
			return errors.New("machine provider changed: use a separate DB_PATH")
		}
		if isFake {
			fake.alive[m.ref.Machine] = true
		}
	}

	_, err = s.db.Exec(`UPDATE machines SET
        problem = CASE vx_machine WHEN '' THEN 'The server restarted. Press Reset.' END,
        state = CASE vx_machine WHEN '' THEN 'error' ELSE 'live' END
        WHERE state IN ('forking', 'resetting')
        OR (kind='student' AND state='waiting'
            AND class_id IN (SELECT id FROM classes WHERE point <> ''))`)
	return err
}

func (s *Service) Wait() { s.jobs.Wait() }
