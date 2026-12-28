package api

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/coder/websocket"
	"github.com/shellhaki/classfork/internal/machines"
)

func Terminal(db *sql.DB, hub *Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ws.SetReadLimit(64 << 10)
		id := r.PathValue("id")
		sessions, err := Sessions(db, r)
		if err != nil {
			log.Printf("sessions: %v", err)
			ws.Close(websocket.StatusInternalError, "")
			return
		}
		if len(sessions) == 0 {
			ws.Close(notSignedIn, "")
			return
		}
		m, err := (&Service{db: db}).one(id)
		if err != nil || !mayUse(sessions, m) {
			ws.Close(notYours, "")
			return
		}
		expiry := expireSocket(ws, sessions, func(s Session) bool { return s.mayUse(m) })
		defer expiry.Stop()
		hub.mu.Lock()
		var ref machines.Ref
		err = db.QueryRow(`SELECT vx_machine, vx_network FROM machines
            WHERE id = ? AND state = 'live'`, id).Scan(&ref.Machine, &ref.Network)
		if err != nil {
			hub.mu.Unlock()
			ws.Close(notReady, "")
			return
		}
		room := hub.room(id, ref)
		hub.mu.Unlock()
		hub.serve(room, ws)
	}
}
