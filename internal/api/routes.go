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
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/shellhaki/classfork/internal/machines"
)

type server struct {
	*Service
	password    string
	secure      bool
	maxStudents int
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

// tooMany counts one failed login or join, and says whether this address has
// failed too often. Only failures count: a whole class shares one address, and
// behind a proxy every visitor may.
func (a *server) tooMany(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := host + r.Pattern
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
	if len(a.tries[key]) >= 10 {
		return true
	}
	a.tries[key] = append(a.tries[key], now)
	return false
}

func slowDown(w http.ResponseWriter) error {
	w.Header().Set("Retry-After", "60")
	return failure{400, "bad-request", "Try again in one minute."}
}

func New(ctx context.Context, db *sql.DB, m machines.Machines, hub *Hub, password string, secure bool, maxStudents int) (http.Handler, *Service, error) {
	live := newLive()
	s := NewService(ctx, db, m, hub, live.changed)
	if err := s.Recover(); err != nil {
		return nil, nil, err
	}
	a := &server{Service: s, password: password, secure: secure, maxStudents: maxStudents, tries: map[string][]time.Time{}}
	mux := http.NewServeMux()
	for _, pattern := range []string{
		"POST /api/teacher/login",
		"POST /api/join",
		"GET /api/me",
		"GET /api/classes",
		"POST /api/classes",
		"GET /api/classes/{id}",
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
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { reject(w, missing) })
	dist := http.Dir("apps/web/dist")
	files := http.FileServer(dist)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			reject(w, missing)
			return
		}
		if f, e := dist.Open(r.URL.Path); e == nil {
			f.Close()
			files.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, "apps/web/dist/index.html")
	})
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reject(w, forbidden) }))
	return guard.Handler(mux), s, nil
}

func identity(ss []Session) (teacher bool, student string) {
	for _, v := range ss {
		if v.Role == "teacher" {
			teacher = true
		} else {
			student = v.MachineID
		}
	}
	return
}

func (a *server) handle(w http.ResponseWriter, r *http.Request) (int, any, error) {
	var b struct {
		Name, Password, Code string
		Replace              bool
		Stuck                *bool
	}
	id := r.PathValue("id")
	public := r.Pattern == "POST /api/teacher/login" || r.Pattern == "POST /api/join"
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil || len(raw) > 0 && (!utf8.Valid(raw) || json.Unmarshal(raw, &b) != nil) {
		return 0, nil, bad
	}
	if r.Pattern == "POST /api/teacher/login" {
		if !RightPassword(b.Password, a.password) {
			if a.tooMany(r) {
				return 0, nil, slowDown(w)
			}
			return 0, nil, unauthorized
		}
		return 204, nil, StartSession(a.db, w, "teacher", "", a.secure)
	}
	ss, e := Sessions(a.db, r)
	if e != nil {
		return 0, nil, e
	}
	teacher, student := identity(ss)
	if !public && len(ss) == 0 {
		return 0, nil, unauthorized
	}
	if strings.Contains(r.Pattern, "/classes") && !teacher {
		return 0, nil, forbidden
	}
	if r.Pattern == "POST /api/classes" || r.Pattern == "POST /api/join" {
		b.Name = strings.TrimSpace(b.Name)
		if b.Name == "" || utf8.RuneCountInString(b.Name) > 40 || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 {
			return 0, nil, bad
		}
	}
	switch r.Pattern {
	case "GET /api/classes":
		v, e := list(a.db)
		return 200, v, e
	case "GET /api/classes/{id}":
		v, e := a.class(id)
		return 200, v, e
	case "POST /api/classes":
		v, e := a.create(b.Name)
		return 201, v, e
	case "POST /api/classes/{id}/fork":
		if !b.Replace {
			return 0, nil, bad
		}
		if _, e := a.point(id); e != nil {
			return 0, nil, e
		}
		return 202, nil, a.ForkClass(id)
	case "POST /api/join":
		if strings.TrimSpace(b.Code) == "" {
			return 0, nil, bad
		}
		v, e := a.join(w, strings.ToUpper(strings.TrimSpace(b.Code)), b.Name)
		if errors.Is(e, sql.ErrNoRows) && a.tooMany(r) {
			return 0, nil, slowDown(w)
		}
		return 201, v, e
	case "GET /api/me":
		if student == "" {
			return 0, nil, unauthorized
		}
		v, _, e := a.student(student)
		return 200, v, e
	}
	if !MayUse(ss, id) {
		return 0, nil, forbidden
	}
	m, e := a.one(id)
	if e != nil {
		return 0, nil, e
	}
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

func (a *server) create(name string) (ClassView, error) {
	id, tid := rand.Text(), rand.Text()
	tx, e := a.db.Begin()
	if e != nil {
		return ClassView{}, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT INTO classes(id,name,code,created_at) VALUES(?,?,?,?)", id, name, ClassCode(), now()); e != nil {
		return ClassView{}, e
	}
	if _, e = tx.Exec("INSERT INTO machines(id,class_id,kind,owner,state) VALUES(?,?,'teacher','Teacher','forking')", tid, id); e != nil {
		return ClassView{}, e
	}
	if e = tx.Commit(); e != nil {
		return ClassView{}, e
	}
	if e = a.StartTeacher(tid); e != nil {
		return ClassView{}, e
	}
	return a.class(id)
}

func (a *server) join(w http.ResponseWriter, code, name string) (StudentView, error) {
	var v StudentView
	tx, e := a.db.Begin()
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	var class string
	if e = tx.QueryRow("SELECT id FROM classes WHERE code=?", code).Scan(&class); e != nil {
		return v, e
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
	if len(used) >= a.maxStudents {
		return v, failure{503, "no-room", "The class is full."}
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
