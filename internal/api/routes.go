package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/shellhaki/classfork/internal/machines"
)

type server struct {
	*Service
	secure      bool
	maxStudents int
	maxClasses  int
	passwords   sync.Mutex // one check at a time, so that guessing cannot use up the processors
	mu          sync.Mutex
	tries       map[string][]time.Time
}

type failure struct {
	status    int
	code, msg string
}

func (f failure) Error() string { return f.code }

var (
	bad          = failure{400, "bad-request", "Check the request."}
	unauthorized = failure{401, "not-signed-in", "Please sign in."}
	forbidden    = failure{403, "not-yours", "Access denied."}
	missing      = failure{404, "not-found", "Not found."}
)

func reject(w http.ResponseWriter, e error) {
	var f failure
	switch {
	case errors.As(e, &f):
	case errors.Is(e, sql.ErrNoRows):
		f = missing
	case errors.Is(e, ErrBusy):
		f = failure{409, "busy", "Try again shortly."}
	default:
		log.Printf("API failure (%T)", e)
		f = failure{503, "machine-failed", "Please try again."}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": f.code, "message": f.msg}})
}

// tooMany counts one failure, or one new class, and says whether this address
// has had too many. Joining well does not count: a whole class shares one
// address, and behind a proxy every visitor may.
func (a *server) tooMany(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := host + r.Pattern
	if a.recent(key) >= 10 {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tries[key] = append(a.tries[key], time.Now())
	return false
}

// recent says how often this key was counted in the last minute.
func (a *server) recent(key string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, times := range a.tries {
		for len(times) > 0 && now.Sub(times[0]) >= time.Minute {
			times = times[1:]
		}
		if len(times) == 0 {
			delete(a.tries, k)
		} else {
			a.tries[k] = times
		}
	}
	return len(a.tries[key])
}

// rightPassword also limits wrong passwords per class, whoever sends them.
func (a *server) rightPassword(w http.ResponseWriter, class, given, stored string) error {
	a.passwords.Lock()
	defer a.passwords.Unlock()
	key := "class " + class
	if a.recent(key) >= 20 {
		return slowDown(w)
	}
	if !RightPassword(given, stored) {
		a.mu.Lock()
		a.tries[key] = append(a.tries[key], time.Now())
		a.mu.Unlock()
		return failure{401, "not-signed-in", "Wrong password for this class. Ask your teacher."}
	}
	return nil
}

func slowDown(w http.ResponseWriter) error {
	w.Header().Set("Retry-After", "60")
	return failure{400, "bad-request", "Try again in one minute."}
}

func New(ctx context.Context, db *sql.DB, m machines.Machines, hub *Hub, secure bool, maxStudents, maxClasses int) (http.Handler, *Service, error) {
	live := newLive()
	s := NewService(ctx, db, m, hub, live.changed)
	if err := s.Recover(); err != nil {
		return nil, nil, err
	}
	a := &server{Service: s, secure: secure, maxStudents: maxStudents, maxClasses: maxClasses, tries: map[string][]time.Time{}}
	mux := http.NewServeMux()
	for _, pattern := range []string{
		"POST /api/teacher/login",
		"POST /api/join",
		"GET /api/me",
		"GET /api/classes",
		"POST /api/classes",
		"GET /api/classes/{id}",
		"DELETE /api/classes/{id}",
		"POST /api/classes/{id}/key",
		"POST /api/classes/{id}/fork",
		"POST /api/machines/{id}/stuck",
		"POST /api/machines/{id}/reset",
		"POST /api/machines/{id}/debug",
		"DELETE /api/machines/{id}",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			status, data, e := a.handle(w, r)
			if e != nil {
				reject(w, e)
				return
			}
			w.WriteHeader(status)
			if data != nil {
				json.NewEncoder(w).Encode(data)
			}
		})
	}
	mux.HandleFunc("GET /api/machines/{id}/terminal", Terminal(db, hub))
	mux.HandleFunc("GET /api/classes/{id}/live", live.socket(s, true))
	mux.HandleFunc("GET /api/me/live", live.socket(s, false))
	go live.memory(s)
	go live.tidy(s)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { reject(w, missing) })
	dist := http.Dir("apps/web/dist")
	files := http.FileServer(dist)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			reject(w, missing)
			return
		}
		built := strings.HasPrefix(r.URL.Path, "/assets/")
		if f, e := dist.Open(r.URL.Path); e == nil {
			info, e := f.Stat()
			f.Close()
			if e == nil && !info.IsDir() {
				if built { // the name changes with the content
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		if built {
			http.NotFound(w, r)
			return
		}
		// The page names the built files, so an old copy of it asks for files that are gone.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, "apps/web/dist/index.html")
	})
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reject(w, forbidden) }))
	return guard.Handler(mux), s, nil
}

func studentOf(ss []Session) string {
	for _, s := range ss {
		if s.Role == "student" {
			return s.MachineID
		}
	}
	return ""
}

func runs(ss []Session, classID string) bool {
	return slices.ContainsFunc(ss, func(s Session) bool { return s.runs(classID) })
}

func (a *server) handle(w http.ResponseWriter, r *http.Request) (int, any, error) {
	var b struct {
		Name, Password, Code, Key string
		Replace                   bool
		Stuck                     *bool
	}
	id := r.PathValue("id")
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil || len(raw) > 0 && (!utf8.Valid(raw) || json.Unmarshal(raw, &b) != nil) {
		return 0, nil, bad
	}
	switch r.Pattern {
	case "POST /api/teacher/login":
		v, e := a.useKey(w, r, b.Key)
		if errors.Is(e, unauthorized) && a.tooMany(r) {
			return 0, nil, slowDown(w)
		}
		return 200, v, e
	case "POST /api/classes", "POST /api/join":
		b.Name = strings.TrimSpace(b.Name)
		if b.Name == "" || utf8.RuneCountInString(b.Name) > 40 || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 {
			return 0, nil, bad
		}
		if r.Pattern == "POST /api/join" {
			if strings.TrimSpace(b.Code) == "" {
				return 0, nil, bad
			}
			v, e := a.join(w, r, strings.ToUpper(strings.TrimSpace(b.Code)), b.Password, b.Name)
			if errors.Is(e, sql.ErrNoRows) && a.tooMany(r) {
				return 0, nil, slowDown(w)
			}
			return 201, v, e
		}
		if n := utf8.RuneCountInString(b.Password); n < 4 || n > 100 {
			return 0, nil, failure{400, "bad-request", "Use a password of at least 4 characters."}
		}
		if a.tooMany(r) {
			return 0, nil, slowDown(w)
		}
		v, e := a.create(w, r, b.Name, b.Password)
		return 201, v, e
	}
	ss, e := Sessions(a.db, r)
	if e != nil {
		return 0, nil, e
	}
	if len(ss) == 0 {
		return 0, nil, unauthorized
	}
	student := studentOf(ss)
	if strings.Contains(r.Pattern, "/classes/{id}") && !runs(ss, id) {
		return 0, nil, forbidden
	}
	switch r.Pattern {
	case "GET /api/classes":
		var mine []string
		for _, s := range ss {
			mine = append(mine, s.Classes...)
		}
		v, e := list(a.db, mine)
		return 200, v, e
	case "GET /api/classes/{id}":
		v, e := a.class(id)
		return 200, v, e
	case "DELETE /api/classes/{id}":
		return 202, nil, a.EndClass(id)
	case "POST /api/classes/{id}/key":
		key := rand.Text()
		_, e := a.db.Exec("UPDATE classes SET teacher_key=? WHERE id=?", hash(key), id)
		return 201, map[string]string{"key": key}, e
	case "POST /api/classes/{id}/fork":
		if !b.Replace {
			return 0, nil, bad
		}
		if _, e := a.point(id); e != nil {
			return 0, nil, e
		}
		return 202, nil, a.ForkClass(id)
	case "GET /api/me":
		if student == "" {
			return 0, nil, unauthorized
		}
		v, _, e := a.student(student)
		return 200, v, e
	}
	m, e := a.one(id)
	if e != nil {
		return 0, nil, e
	}
	if !mayUse(ss, m) {
		return 0, nil, forbidden
	}
	teacher := runs(ss, m.classID)
	switch r.Pattern {
	case "POST /api/machines/{id}/stuck":
		if student != id {
			return 0, nil, forbidden
		}
		if b.Stuck == nil {
			return 0, nil, bad
		}
		_, e = a.db.Exec("UPDATE machines SET stuck_since=CASE WHEN ? THEN coalesce(stuck_since,?) END WHERE id=?", *b.Stuck, now(), id)
		a.changed(m.classID)
		return 204, nil, e
	case "POST /api/machines/{id}/reset":
		if m.kind == "teacher" {
			return 202, nil, a.StartTeacher(id)
		}
		if m.kind != "student" {
			return 0, nil, bad
		}
		p, e := a.point(m.classID)
		if e != nil {
			return 0, nil, e
		}
		if p.Point == "" {
			return 0, nil, ErrBusy
		}
		return 202, nil, a.StartStudent(id, "resetting")
	case "POST /api/machines/{id}/debug":
		if !teacher || m.kind != "student" {
			return 0, nil, forbidden
		}
		v, e := a.copyStudent(m)
		return 202, v, e
	case "DELETE /api/machines/{id}":
		if !teacher || m.kind != "debug" {
			return 0, nil, forbidden
		}
		return 204, nil, a.removeDebug(m)
	}
	return 0, nil, missing
}

// hasRoom counts every machine on the server except copies. One of them is the
// teacher's, so a class alone on the server can have maxStudents.
func (a *server) hasRoom(tx *sql.Tx) (bool, error) {
	var n int
	e := tx.QueryRow("SELECT count(*) FROM machines WHERE kind<>'debug'").Scan(&n)
	return n <= a.maxStudents, e
}

// useKey makes this browser a teacher of the class that made the key. A key
// works once.
func (a *server) useKey(w http.ResponseWriter, r *http.Request, key string) (Summary, error) {
	var v Summary
	tx, e := a.db.Begin()
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	e = tx.QueryRow("UPDATE classes SET teacher_key='' WHERE teacher_key=? AND teacher_key<>'' AND ending='' RETURNING id,name,code", hash(key)).
		Scan(&v.ID, &v.Name, &v.Code)
	if errors.Is(e, sql.ErrNoRows) {
		return v, unauthorized
	}
	if e == nil {
		e = Teach(tx, w, r, v.ID, a.secure)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		w.Header().Del("Set-Cookie")
	}
	return v, e
}

func (a *server) create(w http.ResponseWriter, r *http.Request, name, password string) (ClassView, error) {
	id, tid := rand.Text(), rand.Text()
	a.passwords.Lock()
	stored := HashPassword(password)
	a.passwords.Unlock()
	tx, e := a.db.Begin()
	if e != nil {
		return ClassView{}, e
	}
	defer tx.Rollback()
	var classes int
	if e = tx.QueryRow("SELECT count(*) FROM classes").Scan(&classes); e != nil {
		return ClassView{}, e
	}
	if room, e := a.hasRoom(tx); e != nil {
		return ClassView{}, e
	} else if !room || classes >= a.maxClasses {
		return ClassView{}, failure{503, "no-room", "The server is full. Try again when another class has ended."}
	}
	if _, e = tx.Exec("INSERT INTO classes(id,name,code,password,created_at) VALUES(?,?,?,?,?)", id, name, ClassCode(), stored, now()); e != nil {
		return ClassView{}, e
	}
	if _, e = tx.Exec("INSERT INTO machines(id,class_id,kind,owner,state) VALUES(?,?,'teacher','Teacher','forking')", tid, id); e != nil {
		return ClassView{}, e
	}
	if e = Teach(tx, w, r, id, a.secure); e != nil {
		return ClassView{}, e
	}
	if e = tx.Commit(); e != nil {
		w.Header().Del("Set-Cookie")
		return ClassView{}, e
	}
	if e = a.StartTeacher(tid); e != nil {
		return ClassView{}, e
	}
	return a.class(id)
}

// joined finds the machine this browser already has in the class under this
// name. Joining again must not cost the student their work, or the class a place.
func (a *server) joined(r *http.Request, class, name string) (StudentView, bool, error) {
	ss, e := Sessions(a.db, r)
	if e != nil {
		return StudentView{}, false, e
	}
	id := studentOf(ss)
	if id == "" {
		return StudentView{}, false, nil
	}
	v, in, e := a.student(id)
	if errors.Is(e, sql.ErrNoRows) {
		return StudentView{}, false, nil
	}
	same := in == class && (v.Name == name || strings.HasPrefix(v.Name, name+" ("))
	return v, same && e == nil, e
}

func (a *server) join(w http.ResponseWriter, r *http.Request, code, password, name string) (StudentView, error) {
	var v StudentView
	var class, stored string
	const open = "SELECT id,password FROM classes WHERE code=? AND ending=''"
	if e := a.db.QueryRow(open, code).Scan(&class, &stored); e != nil {
		return v, e
	}
	if e := a.rightPassword(w, class, password, stored); e != nil {
		return v, e
	}
	if v, ok, e := a.joined(r, class, name); ok || e != nil {
		return v, e
	}
	tx, e := a.db.Begin()
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	if e = tx.QueryRow(open, code).Scan(&class, &stored); e != nil {
		return v, e // it ended a moment ago
	}
	rows, e := tx.Query("SELECT owner FROM machines WHERE class_id=? AND kind='student'", class)
	if e != nil {
		return v, e
	}
	used := map[string]bool{}
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			rows.Close()
			return v, e
		}
		used[n] = true
	}
	if e = rows.Err(); e != nil {
		return v, e
	}
	if room, e := a.hasRoom(tx); e != nil {
		return v, e
	} else if !room {
		return v, failure{503, "no-room", "The server is full. Tell your teacher."}
	}
	owner := name
	for i := 2; used[owner]; i++ {
		owner = fmt.Sprintf("%s (%d)", name, i)
	}
	id := rand.Text()
	if _, e = tx.Exec("INSERT INTO machines(id,class_id,kind,owner) VALUES(?,?,'student',?)", id, class, owner); e != nil {
		return v, e
	}
	if e = StartSession(tx, w, "student", id, a.secure); e != nil {
		return v, e
	}
	if e = tx.Commit(); e != nil {
		w.Header().Del("Set-Cookie")
		return v, e
	}
	a.changed(class)
	if e = a.StartStudent(id, "forking"); e != nil && !errors.Is(e, ErrBusy) {
		return v, e
	}
	v, _, e = a.student(id)
	return v, e
}
