package api

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type Session struct {
	Role, MachineID string
	Classes         []string // for a teacher: the classes this browser may run
	expires         int64
}

func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func StartSession(db interface {
	Exec(string, ...any) (sql.Result, error)
}, w http.ResponseWriter, role, machineID string, secure bool) error {
	token := rand.Text()
	_, err := db.Exec("INSERT INTO sessions VALUES (?, ?, ?, ?)",
		hash(token), role, machineID, time.Now().Add(day).Unix())
	if err != nil {
		return err
	}
	setCookie(w, role, token, secure)
	return nil
}

const day = 24 * time.Hour

func setCookie(w http.ResponseWriter, role, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: "cf_" + role, Value: token, Path: "/api", MaxAge: int(day.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	})
}

// Teach lets this browser run one more class. A browser has one teacher cookie
// for all its classes.
func Teach(tx *sql.Tx, w http.ResponseWriter, r *http.Request, classID string, secure bool) error {
	token := ""
	if cookie, err := r.Cookie("cf_teacher"); err == nil {
		kept, err := tx.Exec("UPDATE sessions SET expires_at = ? WHERE token_hash = ? AND role = 'teacher' AND expires_at > ?",
			time.Now().Add(day).Unix(), hash(cookie.Value), time.Now().Unix())
		if err != nil {
			return err
		}
		if n, _ := kept.RowsAffected(); n == 1 {
			token = cookie.Value
		}
	}
	if token == "" {
		token = rand.Text()
		if _, err := tx.Exec("INSERT INTO sessions VALUES (?, 'teacher', '', ?)", hash(token), time.Now().Add(day).Unix()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO teaching VALUES (?, ?)", hash(token), classID); err != nil {
		return err
	}
	setCookie(w, "teacher", token, secure)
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
		if role == "teacher" {
			if session.Classes, err = teaches(db, hash(cookie.Value)); err != nil {
				return nil, err
			}
		}
		found = append(found, session)
	}
	return found, nil
}

func teaches(db *sql.DB, token string) ([]string, error) {
	rows, err := db.Query("SELECT class_id FROM teaching WHERE token_hash = ?", token)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var classes []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		classes = append(classes, id)
	}
	return classes, rows.Err()
}

func mayUse(sessions []Session, m machine) bool {
	for _, s := range sessions {
		if s.mayUse(m) {
			return true
		}
	}
	return false
}

// HashPassword is slow on purpose: people use the same password in other places.
func HashPassword(password string) string {
	salt := rand.Text()
	return salt + ":" + stretch(password, salt)
}

func stretch(password, salt string) string {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 200_000, 32)
	if err != nil {
		panic(err) // only for a wrong key length
	}
	return hex.EncodeToString(key)
}

func RightPassword(given, stored string) bool {
	salt, want, ok := strings.Cut(stored, ":")
	return ok && subtle.ConstantTimeCompare([]byte(stretch(given, salt)), []byte(want)) == 1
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

func (s Session) mayUse(m machine) bool {
	if s.Role == "teacher" {
		return s.runs(m.classID)
	}
	return m.id != "" && s.MachineID == m.id
}

func (s Session) runs(classID string) bool {
	return s.Role == "teacher" && slices.Contains(s.Classes, classID)
}
