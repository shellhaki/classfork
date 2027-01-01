package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type rig struct {
	t    *testing.T
	db   *sql.DB
	s    *Service
	hub  *Hub
	fake *Fake
	web  *httptest.Server
}

func setup(t *testing.T) *rig {
	t.Helper()
	db, err := OpenDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	fake := NewFake(0)
	hub := NewHub(ctx, fake)
	handler, service, err := New(ctx, db, fake, hub, false, 40, 3)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(func() { stop(); service.Wait(); web.Close(); db.Close() })
	return &rig{t, db, service, hub, fake, web}
}

// browser is one person with their own cookies.
type browser struct {
	*rig
	http.Client
}

func (r *rig) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{r, http.Client{Jar: jar}}
}

func (b *browser) call(method, path, body string, out any) int {
	b.t.Helper()
	req, _ := http.NewRequest(method, b.web.URL+"/api"+path, strings.NewReader(body))
	res, err := b.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && json.Unmarshal(raw, out) != nil {
		b.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	return res.StatusCode
}

func (b *browser) want(status int, method, path, body string) {
	b.t.Helper()
	if got := b.call(method, path, body, nil); got != status {
		b.t.Errorf("%s %s = %d, want %d", method, path, got, status)
	}
}

func (r *rig) teacher() *browser {
	r.t.Helper()
	return r.browser()
}

func (b *browser) class() ClassView {
	b.t.Helper()
	var c ClassView
	if got := b.call("POST", "/classes", `{"name":"Web","password":"pass"}`, &c); got != 201 {
		b.t.Fatal("create class:", got)
	}
	b.settle(c.ID)
	return c
}

func (r *rig) join(code, name string) (*browser, string) {
	r.t.Helper()
	b := r.browser()
	var me StudentView
	if got := b.call("POST", "/join", fmt.Sprintf(`{"code":%q,"password":"pass","name":%q}`, code, name), &me); got != 201 {
		r.t.Fatalf("%s joins: %d", name, got)
	}
	return b, me.Machine.ID
}

// settle waits until nothing is being made or replaced.
func (r *rig) settle(class string) ClassView {
	r.t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		r.s.mu.Lock()
		busy := len(r.s.working)
		r.s.mu.Unlock()
		if busy == 0 && !r.s.Forking(class) {
			c, err := r.s.class(class)
			if err != nil {
				r.t.Fatal(err)
			}
			return c
		}
	}
	r.t.Fatal("still busy after a minute")
	return ClassView{}
}

func states(ms []MachineView) map[string]int {
	n := map[string]int{}
	for _, m := range ms {
		n[m.State]++
	}
	return n
}

func (b *browser) dial(path, origin string) (*websocket.Conn, error) {
	h := http.Header{}
	u, _ := url.Parse(b.web.URL + "/api" + path)
	for _, c := range b.Jar.Cookies(u) {
		h.Add("Cookie", c.String())
	}
	if origin == "" {
		origin = b.web.URL
	}
	h.Set("Origin", origin)
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	ws, _, err := websocket.Dial(ctx, "ws"+u.String()[4:], &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		ws.SetReadLimit(1 << 20)
		b.t.Cleanup(func() { ws.CloseNow() })
	}
	return ws, err
}

func (b *browser) open(path string) *websocket.Conn {
	b.t.Helper()
	ws, err := b.dial(path, "")
	if err != nil {
		b.t.Fatal(path, err)
	}
	return ws
}

func until(ws *websocket.Conn, want string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	var got bytes.Buffer
	for !strings.Contains(got.String(), want) {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return got.String(), err
		}
		got.Write(data)
	}
	return got.String(), nil
}

func (r *rig) closes(ws *websocket.Conn, code websocket.StatusCode, what string) {
	r.t.Helper()
	if _, err := until(ws, "this text never comes"); websocket.CloseStatus(err) != code {
		r.t.Errorf("%s: closed with %v, want %d", what, err, code)
	}
}

func TestWholeClassJoinsFromOneAddress(t *testing.T) {
	r := setup(t)
	c := r.teacher().class()
	for i := range 40 {
		r.join(c.Code, fmt.Sprint("Student ", i))
	}
	late := r.browser()
	late.want(503, "POST", "/join", `{"code":"`+c.Code+`","password":"pass","name":"One too many"}`)
	late.want(503, "POST", "/classes", `{"name":"No room","password":"pass"}`)
}

func TestWrongTriesAreLimited(t *testing.T) {
	r := setup(t)
	c := r.teacher().class()
	b := r.browser()
	for range 10 {
		b.want(404, "POST", "/join", `{"code":"WRONG1","password":"pass","name":"x"}`)
		b.want(401, "POST", "/teacher/login", `{"key":"wrong"}`)
		b.want(401, "POST", "/join", `{"code":"`+c.Code+`","password":"wrong","name":"x"}`)
	}
	b.want(400, "POST", "/join", `{"code":"WRONG1","password":"pass","name":"x"}`)
	b.want(400, "POST", "/teacher/login", `{"key":"wrong"}`)
	r.join(c.Code, "Ada") // the right answer still works
	for range 10 {
		b.want(401, "POST", "/join", `{"code":"`+c.Code+`","password":"","name":"x"}`)
	}
	// Now even the right one has to wait, or guessing would go on for ever.
	b.want(400, "POST", "/join", `{"code":"`+c.Code+`","password":"pass","name":"x"}`)
}

func TestCreateLimits(t *testing.T) {
	r := setup(t)
	b := r.browser()
	b.want(400, "POST", "/classes", `{"name":"Web","password":"abc"}`)
	b.want(400, "POST", "/classes", `{"name":" ","password":"pass"}`)
	for range 3 {
		b.class()
	}
	var mine []Summary
	if b.call("GET", "/classes", "", &mine); len(mine) != 3 {
		t.Error("one browser must keep all its classes:", mine)
	}
	b.want(503, "POST", "/classes", `{"name":"One too many","password":"pass"}`)
}

func TestTeacherKey(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	var made struct{ Key string }
	if got := teacher.call("POST", "/classes/"+c.ID+"/key", "", &made); got != 201 || made.Key == "" {
		t.Fatal("key:", got)
	}
	laptop := r.browser()
	own := laptop.class() // a teacher of something else already
	laptop.want(403, "GET", "/classes/"+c.ID, "")
	laptop.want(200, "POST", "/teacher/login", `{"key":"`+made.Key+`"}`)
	laptop.want(200, "GET", "/classes/"+c.ID, "")
	laptop.want(200, "GET", "/classes/"+own.ID, "")
	r.browser().want(401, "POST", "/teacher/login", `{"key":"`+made.Key+`"}`) // works once
	r.browser().want(401, "POST", "/teacher/login", `{"key":""}`)
}

func TestEndClass(t *testing.T) {
	r := setup(t)
	teacher, other := r.teacher(), r.teacher()
	c, kept := teacher.class(), other.class()
	ada, id := r.join(c.Code, "Ada")
	r.join(c.Code, "Tobi")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	teacher.want(409, "DELETE", "/classes/"+c.ID, "") // not in the middle of a fork
	r.settle(c.ID)
	teacher.want(202, "POST", "/machines/"+id+"/debug", "")
	r.settle(c.ID)
	mine := ada.open("/machines/" + id + "/terminal")
	if _, err := until(mine, "Fake terminal"); err != nil {
		t.Fatal(err)
	}

	teacher.want(202, "DELETE", "/classes/"+c.ID, "")
	r.closes(mine, replaced, "the terminal of an ended class")
	ada.want(401, "GET", "/me", "")
	r.closes(ada.open("/machines/"+id+"/terminal"), notSignedIn, "terminal after the end")
	teacher.want(403, "GET", "/classes/"+c.ID, "")
	r.browser().want(404, "POST", "/join", `{"code":"`+c.Code+`","password":"pass","name":"Late"}`)
	r.s.Wait()
	var left int
	if err := r.db.QueryRow("SELECT count(*) FROM classes").Scan(&left); err != nil || left != 1 {
		t.Error("classes left:", left, err)
	}
	if m, _ := r.fake.ReadMemory(context.Background()); m.Machines != 1 {
		t.Errorf("%d machines are left, want only the other class's teacher", m.Machines)
	}
	other.want(200, "GET", "/classes/"+kept.ID, "")
}

func TestOldClassesEnd(t *testing.T) {
	r := setup(t)
	open, idle := r.teacher().class(), r.teacher().class()
	on := map[string]bool{open.ID: true}
	left := func() (ids []string) {
		r.s.Wait()
		rows, err := r.db.Query("SELECT id FROM classes")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			rows.Scan(&id)
			ids = append(ids, id)
		}
		return ids
	}
	r.s.EndOld(on, time.Now().Add(50*time.Minute))
	if got := left(); len(got) != 2 {
		t.Fatal("ended too early:", got)
	}
	r.s.EndOld(on, time.Now().Add(70*time.Minute))
	if got := left(); len(got) != 1 || got[0] != open.ID {
		t.Fatal("only the idle class must end:", got, idle.ID)
	}
	r.s.EndOld(on, time.Now().Add(25*time.Hour))
	if got := left(); len(got) != 0 {
		t.Fatal("a day is the limit:", got)
	}
}

func TestWhoMayDoWhat(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	ada, adas := r.join(c.Code, "Ada")
	_, tobis := r.join(c.Code, "Tobi")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	r.settle(c.ID)

	nobody := r.browser()
	for _, call := range [][2]string{
		{"GET", "/me"}, {"GET", "/classes"}, {"GET", "/classes/" + c.ID}, {"DELETE", "/classes/" + c.ID},
		{"POST", "/classes/" + c.ID + "/key"}, {"POST", "/classes/" + c.ID + "/fork"}, {"POST", "/machines/" + adas + "/stuck"},
		{"POST", "/machines/" + adas + "/reset"}, {"POST", "/machines/" + adas + "/debug"},
		{"DELETE", "/machines/" + adas},
	} {
		nobody.want(401, call[0], call[1], "")
	}
	for _, call := range [][2]string{
		{"GET", "/classes/" + c.ID}, {"DELETE", "/classes/" + c.ID}, {"POST", "/classes/" + c.ID + "/key"},
		{"POST", "/classes/" + c.ID + "/fork"}, {"POST", "/machines/" + tobis + "/stuck"},
		{"POST", "/machines/" + tobis + "/reset"}, {"POST", "/machines/" + adas + "/debug"},
		{"POST", "/machines/" + c.Teacher.ID + "/reset"},
		{"DELETE", "/machines/" + adas}, {"DELETE", "/machines/" + tobis},
	} {
		ada.want(403, call[0], call[1], `{"replace":true,"stuck":true,"name":"x"}`)
	}
	teacher.want(403, "DELETE", "/machines/"+adas, "") // only copies can be removed

	stranger := r.teacher() // runs another class
	stranger.class()
	for _, call := range [][2]string{
		{"GET", "/classes/" + c.ID}, {"DELETE", "/classes/" + c.ID}, {"POST", "/classes/" + c.ID + "/key"},
		{"POST", "/classes/" + c.ID + "/fork"}, {"POST", "/machines/" + adas + "/reset"},
		{"POST", "/machines/" + adas + "/debug"}, {"POST", "/machines/" + c.Teacher.ID + "/reset"},
	} {
		stranger.want(403, call[0], call[1], `{"replace":true}`)
	}
	r.closes(stranger.open("/machines/"+adas+"/terminal"), notYours, "another class's terminal")
	r.closes(stranger.open("/classes/"+c.ID+"/live"), notYours, "another class's live updates")

	r.closes(nobody.open("/machines/"+adas+"/terminal"), notSignedIn, "terminal, signed out")
	r.closes(nobody.open("/me/live"), notSignedIn, "live, signed out")
	r.closes(ada.open("/machines/"+tobis+"/terminal"), notYours, "another student's terminal")
	r.closes(ada.open("/machines/"+c.Teacher.ID+"/terminal"), notYours, "the teacher's terminal")
	r.closes(ada.open("/classes/"+c.ID+"/live"), notYours, "the teacher's live updates")
	for _, path := range []string{"/machines/" + adas + "/terminal", "/me/live"} {
		if _, err := ada.dial(path, "http://evil.test"); err == nil {
			t.Error("another website could open", path)
		}
	}
	req, _ := http.NewRequest("POST", r.web.URL+"/api/machines/"+adas+"/reset", nil)
	req.Header.Set("Origin", "http://evil.test")
	if res, err := ada.Do(req); err != nil || res.StatusCode != 403 {
		t.Error("another website could reset a machine", res, err)
	}
}

func TestForkClass(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	fork := "/classes/" + c.ID + "/fork"
	first, _ := r.join(c.Code, "Student 0")
	var me StudentView
	if first.call("GET", "/me", "", &me); me.Machine.State != "waiting" {
		t.Error("before the fork:", me.Machine.State)
	}
	for i := range 19 {
		r.join(c.Code, fmt.Sprint("Student ", i+1))
	}

	r.fake.Fails = 0.3
	teacher.want(202, "POST", fork, `{"replace":true}`)
	teacher.want(409, "POST", fork, `{"replace":true}`)
	time.Sleep(600 * time.Millisecond)
	r.join(c.Code, "During the fork")
	got := states(r.settle(c.ID).Students)
	t.Log("some forks fail:", got)
	if got["live"] == 0 || got["live"]+got["error"] != 21 {
		t.Fatal("one failed fork must not stop the others:", got)
	}

	r.fake.Fails = 0
	teacher.want(202, "POST", fork, `{"replace":true}`)
	if got = states(r.settle(c.ID).Students); got["live"] != 21 {
		t.Fatal("a second fork must repair the failed ones:", got)
	}
	r.join(c.Code, "After the fork")
	if got = states(r.settle(c.ID).Students); got["live"] != 22 {
		t.Fatal("joining after the fork:", got)
	}
	if m, _ := r.fake.ReadMemory(context.Background()); m.Machines != 23 {
		t.Fatalf("%d machines are running, want 22 students and the teacher", m.Machines)
	}
}

func TestStuckDebugReset(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	ada, id := r.join(c.Code, "Ada")
	r.closes(ada.open("/machines/"+id+"/terminal"), notReady, "terminal before the fork")
	ada.want(409, "POST", "/machines/"+id+"/reset", "")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	r.settle(c.ID)

	mine, teachers := ada.open("/machines/"+id+"/terminal"), teacher.open("/machines/"+id+"/terminal")
	ctx := context.Background()
	mine.Write(ctx, websocket.MessageText, []byte("{not json"))
	mine.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":100,"rows":30}`))
	mine.Write(ctx, websocket.MessageBinary, []byte("hello"))
	for _, ws := range []*websocket.Conn{mine, teachers} {
		if got, err := until(ws, "hello"); err != nil {
			t.Fatal("both must see what is typed:", got, err)
		}
	}
	if got, err := until(ada.open("/machines/"+id+"/terminal"), "hello"); err != nil {
		t.Fatal("a second tab must see earlier output:", got, err)
	}

	ada.want(204, "POST", "/machines/"+id+"/stuck", `{"stuck":true}`)
	if got := r.settle(c.ID).Students[0]; got.StuckSince == nil {
		t.Error("the stuck flag was lost")
	}
	var copied MachineView
	if got := teacher.call("POST", "/machines/"+id+"/debug", "", &copied); got != 202 {
		t.Fatal("debug:", got)
	}
	if got := states(r.settle(c.ID).Debugs); got["live"] != 1 {
		t.Fatal("the copy is not live:", got)
	}
	mine.Write(ctx, websocket.MessageBinary, []byte("still typing"))
	if got, err := until(mine, "still typing"); err != nil {
		t.Fatal("a copy must not disturb the student:", got, err)
	}
	r.closes(ada.open("/machines/"+copied.ID+"/terminal"), notYours, "the teacher's copy")
	teacher.want(204, "DELETE", "/machines/"+copied.ID, "")

	accepted := 0
	for range 5 {
		if ada.call("POST", "/machines/"+id+"/reset", "", nil) == 202 {
			accepted++
		}
	}
	if accepted != 1 {
		t.Errorf("%d of 5 quick resets ran, want 1", accepted)
	}
	r.closes(mine, replaced, "the student's old terminal")
	r.closes(teachers, replaced, "the teacher's old view")
	after := r.settle(c.ID)
	if m := after.Students[0]; m.State != "live" || m.ID != id || m.StuckSince != nil {
		t.Errorf("after the reset: %+v", m)
	}
	got, err := until(ada.open("/machines/"+id+"/terminal"), "Fake terminal")
	if err != nil || strings.Contains(got, "hello") {
		t.Errorf("a fresh machine must not show old output: %q %v", got, err)
	}
	if m, _ := r.fake.ReadMemory(ctx); m.Machines != 2 {
		t.Errorf("%d machines are left, want the teacher and Ada", m.Machines)
	}
}

func TestLiveUpdates(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	board := teacher.open("/classes/" + c.ID + "/live")
	if _, err := until(board, c.Code); err != nil {
		t.Fatal("the first message must hold the class:", err)
	}
	ada, _ := r.join(c.Code, "Ada")
	mine := ada.open("/me/live")
	for ws, want := range map[*websocket.Conn]string{board: `"owner":"Ada"`, mine: `"state":"waiting"`} {
		if got, err := until(ws, want); err != nil {
			t.Error("no", want, "in", got, err)
		}
	}
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	if got, err := until(mine, `"state":"live"`); err != nil {
		t.Error("the student was not told:", got, err)
	}
	if got, err := until(board, `"type":"memory"`); err != nil {
		t.Error("no memory sample:", got, err)
	}
}

// A browser that stops reading must not slow the shell down or fill the memory.
func TestSlowBrowser(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	ada, id := r.join(c.Code, "Ada")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	r.settle(c.ID)
	slow := ada.open("/machines/" + id + "/terminal")
	if _, err := until(slow, "Fake terminal"); err != nil {
		t.Fatal(err)
	}
	r.hub.mu.Lock()
	room := r.hub.rooms[id]
	r.hub.mu.Unlock()
	line := bytes.Repeat([]byte("y\r\n"), 1000)
	for range 20000 { // about 60 MB
		room.Write(line)
	}
	room.mu.Lock()
	viewers, kept := len(room.viewers), len(room.recent)
	room.mu.Unlock()
	if viewers != 0 || kept > 2*keep {
		t.Errorf("%d slow viewers stayed and %d bytes were kept", viewers, kept)
	}
	r.closes(slow, tooSlow, "the slow browser")
	if _, err := until(ada.open("/machines/"+id+"/terminal"), "y"); err != nil {
		t.Error("coming back must work:", err)
	}
}

func TestRestartInTheMiddle(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	r.join(c.Code, "Had a machine")
	r.join(c.Code, "Had none")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	r.settle(c.ID)
	// What the database holds when the server stops during a fork.
	if _, err := r.db.Exec(`UPDATE machines SET state='forking' WHERE kind='student'`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE machines SET vx_machine='', vx_network='' WHERE owner='Had none'`); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Recover(); err != nil {
		t.Fatal(err)
	}
	if got := states(r.settle(c.ID).Students); got["live"] != 1 || got["error"] != 1 {
		t.Error("after a restart:", got)
	}
}

func TestPasswordsAndCodes(t *testing.T) {
	if len(ClassCode()) != 6 || !RightPassword("a", HashPassword("a")) || RightPassword("b", HashPassword("a")) || RightPassword("", "") {
		t.Error("codes or passwords are checked wrongly")
	}
	if mayUse([]Session{{Role: "student"}}, machine{}) {
		t.Error("a student without a machine may use nothing")
	}
}

func TestFailedResetKeepsTheOldMachine(t *testing.T) {
	r := setup(t)
	teacher := r.teacher()
	c := teacher.class()
	ada, id := r.join(c.Code, "Ada")
	teacher.want(202, "POST", "/classes/"+c.ID+"/fork", `{"replace":true}`)
	r.settle(c.ID)
	mine := ada.open("/machines/" + id + "/terminal")
	if _, err := until(mine, "Fake terminal"); err != nil {
		t.Fatal(err)
	}
	before, err := r.s.one(id)
	if err != nil {
		t.Fatal(err)
	}

	r.fake.Fails = 1
	ada.want(202, "POST", "/machines/"+id+"/reset", "")
	teacher.want(202, "POST", "/machines/"+c.Teacher.ID+"/reset", "")
	after := r.settle(c.ID)
	for _, m := range []MachineView{after.Students[0], after.Teacher} {
		if m.State != "live" || m.ForkMs != nil {
			t.Errorf("%s after a failed reset: %+v", m.Owner, m)
		}
	}
	if now, err := r.s.one(id); err != nil || now.ref != before.ref {
		t.Error("the student's machine changed:", now, err)
	}
	if _, err := until(ada.open("/machines/"+id+"/terminal"), "Fake terminal"); err != nil {
		t.Error("the old machine must still open:", err)
	}

	r.fake.Fails = 0
	ada.want(202, "POST", "/machines/"+id+"/reset", "")
	if m := r.settle(c.ID).Students[0]; m.State != "live" || m.ForkMs == nil {
		t.Errorf("the next reset must work: %+v", m)
	}
}

func TestJoiningAgain(t *testing.T) {
	r := setup(t)
	c := r.teacher().class()
	ada, id := r.join(c.Code, "Ada")
	_, other := r.join(c.Code, "Ada") // somebody else with the same name
	if other == id {
		t.Fatal("two people share a machine")
	}
	again := func(password, name string) (StudentView, int) {
		var me StudentView
		code := ada.call("POST", "/join", fmt.Sprintf(`{"code":%q,"password":%q,"name":%q}`, c.Code, password, name), &me)
		return me, code
	}
	if me, code := again("pass", "Ada"); code != 201 || me.Machine.ID != id {
		t.Errorf("joining again must give the same machine: %d %+v", code, me)
	}
	if _, code := again("wrong", "Ada"); code != 401 {
		t.Error("joining again still needs the password:", code)
	}
	if me, code := again("pass", "Bola"); code != 201 || me.Machine.ID == id {
		t.Errorf("another person on this browser needs their own: %d %+v", code, me)
	}
}

func TestStaticFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("apps/web/dist/assets", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"index.html": "the app", "assets/a.js": "code"} {
		if err := os.WriteFile("apps/web/dist/"+name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := setup(t)
	for _, want := range []struct {
		path   string
		status int
		body   string
		cache  string
	}{
		{"/", 200, "the app", "no-cache"},
		{"/teach/abc", 200, "the app", "no-cache"},
		{"/assets/a.js", 200, "code", "public, max-age=31536000, immutable"},
		{"/assets/old.js", 404, "", ""}, // never the page: a browser would run it as code
		{"/assets/", 404, "", ""},       // no list of files
	} {
		res, err := http.Get(r.web.URL + want.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != want.status || want.body != "" && string(body) != want.body || res.Header.Get("Cache-Control") != want.cache {
			t.Errorf("%s: %d %q %q", want.path, res.StatusCode, body, res.Header.Get("Cache-Control"))
		}
	}
}
