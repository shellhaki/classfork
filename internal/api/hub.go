package api

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/shellhaki/classfork/internal/machines"
)

const (
	notSignedIn = websocket.StatusCode(4001)
	notYours    = websocket.StatusCode(4003)
	notReady    = websocket.StatusCode(4004)
	tooSlow     = websocket.StatusCode(4008)
	replaced    = websocket.StatusCode(4009)
	keep        = 64 << 10
)

type Hub struct {
	ctx      context.Context
	machines machines.Machines
	mu       sync.Mutex
	rooms    map[string]*room
}

func NewHub(ctx context.Context, m machines.Machines) *Hub {
	return &Hub{ctx: ctx, machines: m, rooms: map[string]*room{}}
}

type room struct {
	ref     machines.Ref
	ready   chan struct{}
	shell   machines.Shell
	input   sync.Mutex
	err     error
	mu      sync.Mutex
	recent  []byte
	viewers map[*viewer]bool
	ended   websocket.StatusCode
	leaving bool // its machine is being replaced, so the shell will end first
}

type viewer struct {
	out  chan []byte
	once sync.Once
	done chan struct{}
	code websocket.StatusCode
}

func (v *viewer) end(code websocket.StatusCode) {
	v.once.Do(func() { v.code = code; close(v.done) })
}

func (r *room) Write(p []byte) (int, error) {
	chunk := append([]byte(nil), p...)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recent = append(r.recent, chunk...)
	if len(r.recent) > 2*keep {
		r.recent = append([]byte(nil), r.recent[len(r.recent)-keep:]...)
	}
	for v := range r.viewers {
		select {
		case v.out <- chunk:
		default:
			v.end(tooSlow)
			delete(r.viewers, v)
		}
	}
	return len(p), nil
}

func (r *room) end(code websocket.StatusCode) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended != 0 {
		return
	}
	r.ended = code
	for v := range r.viewers {
		v.end(code)
	}
	clear(r.viewers)
}

func (h *Hub) room(id string, ref machines.Ref) *room {
	if r := h.rooms[id]; r != nil && r.ref == ref {
		return r
	}
	r := &room{ref: ref, ready: make(chan struct{}), viewers: map[*viewer]bool{}}
	h.rooms[id] = r
	go func() {
		r.shell, r.err = h.machines.OpenShell(h.ctx, ref, 80, 24, r)
		close(r.ready)
		if r.err != nil {
			log.Printf("shell of %s: %T", id, r.err)
			h.forget(id, r)
			return
		}
		_ = r.shell.Wait()
		h.forget(id, r)
		r.mu.Lock()
		code := tooSlow
		if r.leaving {
			code = replaced
		}
		r.mu.Unlock()
		r.end(code)
	}()
	return r
}

func (h *Hub) forget(id string, r *room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[id] == r {
		delete(h.rooms, id)
	}
}

// Replacing says that this machine is about to be swapped for another. The old
// one is gone before Drop is called, and its viewers must hear why.
func (h *Hub) Replacing(id string) {
	h.mu.Lock()
	r := h.rooms[id]
	h.mu.Unlock()
	if r != nil {
		r.mu.Lock()
		r.leaving = true
		r.mu.Unlock()
	}
}

func (h *Hub) Drop(id string) {
	h.mu.Lock()
	r := h.rooms[id]
	delete(h.rooms, id)
	h.mu.Unlock()
	if r == nil {
		return
	}
	r.end(replaced)
	go func() {
		if <-r.ready; r.err == nil {
			_ = r.shell.Close()
		}
	}()
}

func (h *Hub) serve(r *room, ws *websocket.Conn) {
	<-r.ready
	if r.err != nil {
		ws.Close(notReady, "")
		return
	}
	v := &viewer{out: make(chan []byte, 256), done: make(chan struct{})}
	r.mu.Lock()
	if r.ended != 0 {
		v.end(r.ended)
	} else {
		v.out <- append([]byte(nil), r.recent[max(0, len(r.recent)-keep):]...)
		r.viewers[v] = true
	}
	r.mu.Unlock()
	go h.send(v, ws)
	for {
		kind, data, err := ws.Read(h.ctx)
		if err != nil {
			break
		}
		if kind == websocket.MessageBinary {
			r.input.Lock()
			_, err = r.shell.Write(data)
			r.input.Unlock()
			if err != nil {
				break
			}
			continue
		}
		var size struct {
			Type       string
			Cols, Rows uint32
		}
		if json.Unmarshal(data, &size) == nil && size.Type == "resize" &&
			size.Cols > 0 && size.Cols <= 500 && size.Rows > 0 && size.Rows <= 300 {
			r.input.Lock()
			_ = r.shell.Resize(size.Cols, size.Rows)
			r.input.Unlock()
		}
	}
	r.mu.Lock()
	delete(r.viewers, v)
	r.mu.Unlock()
	v.end(websocket.StatusNormalClosure)
}

func (h *Hub) send(v *viewer, ws *websocket.Conn) {
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-h.ctx.Done():
			return
		case chunk := <-v.out:
			ctx, cancel := context.WithTimeout(h.ctx, 10*time.Second)
			err = ws.Write(ctx, websocket.MessageBinary, chunk)
			cancel()
		case <-ping.C:
			ctx, cancel := context.WithTimeout(h.ctx, 10*time.Second)
			err = ws.Ping(ctx)
			cancel()
		case <-v.done:
			ws.Close(v.code, "")
			return
		}
		if err != nil {
			ws.CloseNow()
			return
		}
	}
}
