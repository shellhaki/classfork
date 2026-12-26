package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

type Session struct {
	Role, MachineID string
	expires         int64
}

func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func StartSession(db interface {
	Exec(string, ...any) (sql.Result, error)
}, w http.ResponseWriter, role, machineID string, secure bool) error {
	const day = 24 * time.Hour
	token := rand.Text()
	_, err := db.Exec("INSERT INTO sessions VALUES (?, ?, ?, ?)",
		hash(token), role, machineID, time.Now().Add(day).Unix())
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: "cf_" + role, Value: token, Path: "/api", MaxAge: int(day.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	})
	return nil
}

func Sessions(db *sql.DB, r *http.Request) ([]Session, error) {
	var found []Session
	for _, role := range []string{"teacher", "student"} {
		cookie, err := r.Cookie("cf_" + role)
		if err != nil {
			continue
		}
		session := Session{Role: role}
		err = db.QueryRow(`SELECT machine_id,expires_at FROM sessions
            WHERE token_hash = ? AND role = ? AND expires_at > ?`,
			hash(cookie.Value), role, time.Now().Unix()).Scan(&session.MachineID, &session.expires)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		found = append(found, session)
	}
	return found, nil
}

func MayUse(sessions []Session, machineID string) bool {
	for _, s := range sessions {
		if s.mayUse(machineID) {
			return true
		}
	}
	return false
}

func RightPassword(given, wanted string) bool {
	return wanted != "" && subtle.ConstantTimeCompare([]byte(hash(given)), []byte(hash(wanted))) == 1
}

func ClassCode() string {
	const letters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	code := make([]byte, 0, 6)
	for one := make([]byte, 1); len(code) < 6; {
		rand.Read(one)
		if n := int(one[0]) & 31; n < len(letters) {
			code = append(code, letters[n])
		}
	}
	return string(code)
}

func expireSocket(ws *websocket.Conn, ss []Session, allows func(Session) bool) *time.Timer {
	var expires int64
	for _, s := range ss {
		if allows(s) {
			expires = max(expires, s.expires)
		}
	}
	return time.AfterFunc(time.Until(time.Unix(expires, 0)), func() { ws.Close(notSignedIn, "") })
}

func (s Session) mayUse(id string) bool {
	return s.Role == "teacher" || s.Role == "student" && id != "" && s.MachineID == id
}
