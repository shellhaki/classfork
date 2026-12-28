package api

import (
	"database/sql"
	"slices"
)

type MachineView struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Owner      string  `json:"owner"`
	State      string  `json:"state"`
	StuckSince *string `json:"stuckSince"`
	DebugOf    *string `json:"debugOf"`
	ForkMs     *int64  `json:"forkMs"`
	Problem    *string `json:"problem"`
}

type Summary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type ClassView struct {
	Summary
	Forking  bool          `json:"forking"`
	Teacher  MachineView   `json:"teacher"`
	Students []MachineView `json:"students"`
	Debugs   []MachineView `json:"debugs"`
}

type StudentView struct {
	ClassName string      `json:"className"`
	Name      string      `json:"name"`
	Machine   MachineView `json:"machine"`
}

const columns = "m.id,m.kind,m.owner,m.state,m.stuck_since,m.debug_of,m.fork_ms,m.problem"

func (v *MachineView) fields() []any {
	return []any{&v.ID, &v.Kind, &v.Owner, &v.State, &v.StuckSince, &v.DebugOf, &v.ForkMs, &v.Problem}
}

func (s *Service) student(id string) (StudentView, string, error) {
	var v StudentView
	var class string
	e := s.db.QueryRow("SELECT "+columns+",c.name,c.id FROM machines m JOIN classes c ON c.id=m.class_id WHERE m.id=? AND m.kind='student'", id).Scan(append(v.Machine.fields(), &v.ClassName, &class)...)
	v.Name = v.Machine.Owner
	return v, class, e
}

func (s *Service) class(id string) (ClassView, error) {
	v := ClassView{Forking: s.Forking(id), Students: []MachineView{}, Debugs: []MachineView{}}
	e := s.db.QueryRow("SELECT id,name,code FROM classes WHERE id=?", id).Scan(&v.ID, &v.Name, &v.Code)
	if e != nil {
		return v, e
	}
	rows, e := s.db.Query("SELECT "+columns+" FROM machines m WHERE class_id=? ORDER BY rowid", id)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var m MachineView
		if e = rows.Scan(m.fields()...); e != nil {
			return v, e
		}
		switch m.Kind {
		case "student":
			v.Students = append(v.Students, m)
		case "debug":
			v.Debugs = append(v.Debugs, m)
		case "teacher":
			v.Teacher = m
		}
	}
	return v, rows.Err()
}

func list(db *sql.DB, only []string) ([]Summary, error) {
	out := []Summary{}
	rows, e := db.Query("SELECT id,name,code FROM classes WHERE ending='' ORDER BY rowid DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v Summary
		if e = rows.Scan(&v.ID, &v.Name, &v.Code); e != nil {
			return nil, e
		}
		if slices.Contains(only, v.ID) {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}
