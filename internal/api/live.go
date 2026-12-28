package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type watcher struct {
	class   string
	teacher bool
	updates chan struct{}
	samples chan any
}

type liveHub struct {
	sync.Mutex
	watchers map[*watcher]bool
}

func newLive() *liveHub { return &liveHub{watchers: map[*watcher]bool{}} }
func (l *liveHub) changed(id string) {
	l.Lock()
	defer l.Unlock()
	for w := range l.watchers {
		if w.class == id {
			select {
			case w.updates <- struct{}{}:
			default:
			}
		}
	}
}

func (l *liveHub) teachers() []*watcher {
	l.Lock()
	defer l.Unlock()
	var targets []*watcher
	for w := range l.watchers {
		if w.teacher {
			targets = append(targets, w)
		}
	}
	return targets
}

// open names the classes that somebody has on their screen now.
func (l *liveHub) open() map[string]bool {
	l.Lock()
	defer l.Unlock()
	classes := map[string]bool{}
	for w := range l.watchers {
		classes[w.class] = true
	}
	return classes
}

func (l *liveHub) tidy(s *Service) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
			s.EndOld(l.open(), time.Now())
		}
	}
}

func (l *liveHub) memory(s *Service) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
			targets := l.teachers()
			if len(targets) == 0 {
				continue
			}
			ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
			m, e := s.machines.ReadMemory(ctx)
			cancel()
			if e != nil {
				continue
			}
			msg := map[string]any{"type": "memory", "sample": map[string]any{"at": m.At, "machines": m.Machines, "givenBytes": m.Given, "usedBytes": m.Used, "totalBytes": m.Total}}
			for _, w := range targets {
				select {
				case w.samples <- msg:
				default:
				}
			}
		}
	}
}

func (l *liveHub) socket(s *Service, teacher bool) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		ws, e := websocket.Accept(rw, r, nil)
		if e != nil {
			return
		}
		defer ws.CloseNow()
		ss, e := Sessions(s.db, r)
		if e != nil {
			ws.Close(websocket.StatusInternalError, "")
			return
		}
		if len(ss) == 0 {
			ws.Close(notSignedIn, "")
			return
		}
		id := r.PathValue("id")
		student := studentOf(ss)
		if teacher && !runs(ss, id) || !teacher && student == "" {
			ws.Close(notYours, "")
			return
		}
		expiry := expireSocket(ws, ss, func(s Session) bool { return teacher && s.runs(id) || !teacher && s.Role == "student" })
		defer expiry.Stop()
		if !teacher {
			_, id, e = s.student(student)
		} else {
			_, e = s.point(id)
		}
		if e != nil {
			ws.Close(notReady, "")
			return
		}
		w := &watcher{id, teacher, make(chan struct{}, 1), make(chan any, 1)}
		l.Lock()
		l.watchers[w] = true
		l.Unlock()
		defer func() { l.Lock(); delete(l.watchers, w); l.Unlock() }()
		ctx := ws.CloseRead(s.ctx)
		ping := time.NewTicker(30 * time.Second)
		defer ping.Stop()
		var refresh <-chan time.Time
		initial := true
		for {
			var msg any
			if !initial {
				select {
				case <-ctx.Done():
					return
				case <-ping.C:
					c, cancel := context.WithTimeout(ctx, 10*time.Second)
					e = ws.Ping(c)
					cancel()
					if e != nil {
						return
					}
					continue
				case msg = <-w.samples:
				case <-w.updates:
					if refresh == nil {
						refresh = time.After(100 * time.Millisecond)
					}
					continue
				case <-refresh:
					refresh = nil
				}
			}
			initial = false
			if msg == nil {
				if teacher {
					v, e := s.class(id)
					if e != nil {
						return
					}
					msg = map[string]any{"type": "class", "class": v}
				} else {
					v, _, e := s.student(student)
					if e != nil {
						return
					}
					msg = map[string]any{"type": "me", "me": v}
				}
			}
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			e = wsjson.Write(c, ws, msg)
			cancel()
			if e != nil {
				return
			}
		}
	}
}
