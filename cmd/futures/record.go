package main

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// event is one line of a recording: what happened, and when. A recording holds
// enough to draw the whole search again at its real speed.
type event struct {
	Ms     int64      `json:"ms"`   // since the start
	Kind   string     `json:"kind"` // start, round, fork, screen, failed, freeze, remove, rewind, end
	Round  int        `json:"round,omitempty"`
	Fork   int        `json:"fork"` // its place in the round, or the winner's
	Board  *[4][4]int `json:"board,omitempty"`
	Score  int        `json:"score,omitempty"`
	Moves  int        `json:"moves,omitempty"` // for a rewind: the move it went back to
	Over   bool       `json:"over,omitempty"`
	Pid    string     `json:"pid,omitempty"`
	Forks  int        `json:"forks,omitempty"` // made since the start
	Points int        `json:"points,omitempty"`
}

type recorder struct {
	mu    sync.Mutex
	to    *json.Encoder
	began time.Time
	err   error
}

func newRecorder(to io.Writer) *recorder {
	return &recorder{to: json.NewEncoder(to), began: time.Now()}
}

// add does nothing without a recorder, and keeps the first error for the end.
func (r *recorder) add(e event) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e.Ms = time.Since(r.began).Milliseconds()
	if err := r.to.Encode(e); err != nil && r.err == nil {
		r.err = err
	}
}

func (r *recorder) screen(kind string, round, fork int, s screen) {
	r.add(event{Kind: kind, Round: round, Fork: fork, Board: &s.board, Score: s.score, Moves: s.moves, Over: s.over, Pid: s.pid})
}
