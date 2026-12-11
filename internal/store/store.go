// Package store keeps easypxe's state in one SQLite file: settings (as JSON
// documents), the event log, DHCP leases and the install history.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

// MaxEvents is how many events are kept; older ones are pruned.
const MaxEvents = 5000

const schema = `
CREATE TABLE IF NOT EXISTS kv (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts INTEGER NOT NULL,
	kind TEXT NOT NULL,
	level TEXT NOT NULL,
	mac TEXT NOT NULL DEFAULT '',
	ip TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS leases (
	mac TEXT PRIMARY KEY,
	ip TEXT NOT NULL UNIQUE,
	hostname TEXT NOT NULL DEFAULT '',
	expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS installs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts INTEGER NOT NULL,
	mac TEXT NOT NULL DEFAULT '',
	ip TEXT NOT NULL DEFAULT '',
	host TEXT NOT NULL DEFAULT '',
	entry TEXT NOT NULL DEFAULT '',
	firmware TEXT NOT NULL DEFAULT ''
);`

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: one writer, keeps things simple
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// GetJSON loads key into v. found is false when the key does not exist.
func (s *Store) GetJSON(key string, v any) (found bool, err error) {
	var raw string
	err = s.db.QueryRow(`SELECT value FROM kv WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (s *Store) PutJSON(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO kv(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

type Event struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`  // dhcp, tftp, http, report, system
	Level   string    `json:"level"` // info, warn, error
	MAC     string    `json:"mac,omitempty"`
	IP      string    `json:"ip,omitempty"`
	Message string    `json:"message"`
}

func (s *Store) AddEvent(e Event) (Event, error) {
	res, err := s.db.Exec(`INSERT INTO events(ts, kind, level, mac, ip, message) VALUES(?,?,?,?,?,?)`,
		e.Time.UnixMilli(), e.Kind, e.Level, e.MAC, e.IP, e.Message)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	if e.ID%100 == 0 {
		_, _ = s.db.Exec(`DELETE FROM events WHERE id <= ?`, e.ID-MaxEvents)
	}
	return e, nil
}

// Events returns up to limit events, newest first. kind filters when not "".
func (s *Store) Events(limit int, kind string) ([]Event, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	q := `SELECT id, ts, kind, level, mac, ip, message FROM events`
	args := []any{}
	if kind != "" {
		q += ` WHERE kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var ts int64
		if err := rows.Scan(&e.ID, &ts, &e.Kind, &e.Level, &e.MAC, &e.IP, &e.Message); err != nil {
			return nil, err
		}
		e.Time = time.UnixMilli(ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

type Lease struct {
	MAC      string    `json:"mac"`
	IP       string    `json:"ip"`
	Hostname string    `json:"hostname"`
	Expires  time.Time `json:"expires"`
}

func (s *Store) Leases() ([]Lease, error) {
	rows, err := s.db.Query(`SELECT mac, ip, hostname, expires FROM leases ORDER BY ip`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lease{}
	for rows.Next() {
		var l Lease
		var exp int64
		if err := rows.Scan(&l.MAC, &l.IP, &l.Hostname, &exp); err != nil {
			return nil, err
		}
		l.Expires = time.Unix(exp, 0)
		out = append(out, l)
	}
	return out, rows.Err()
}

// SaveLease stores l, replacing any lease for the same MAC or the same IP.
func (s *Store) SaveLease(l Lease) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM leases WHERE ip = ? AND mac <> ?`, l.IP, l.MAC); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO leases(mac, ip, hostname, expires) VALUES(?,?,?,?)
		ON CONFLICT(mac) DO UPDATE SET ip = excluded.ip, hostname = excluded.hostname, expires = excluded.expires`,
		l.MAC, l.IP, l.Hostname, l.Expires.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteLease(mac string) error {
	_, err := s.db.Exec(`DELETE FROM leases WHERE mac = ?`, mac)
	return err
}

func (s *Store) ClearLeases() error {
	_, err := s.db.Exec(`DELETE FROM leases`)
	return err
}

// MaxInstalls is how many install reports are kept.
const MaxInstalls = 10000

// Install is one finished install ("install finished" report).
type Install struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	MAC      string    `json:"mac,omitempty"`
	IP       string    `json:"ip,omitempty"`
	Host     string    `json:"host,omitempty"`
	Entry    string    `json:"entry,omitempty"` // label of the menu entry at the time
	Firmware string    `json:"firmware,omitempty"`
}

func (s *Store) AddInstall(in Install) error {
	res, err := s.db.Exec(`INSERT INTO installs(ts, mac, ip, host, entry, firmware) VALUES(?,?,?,?,?,?)`,
		in.Time.UnixMilli(), in.MAC, in.IP, in.Host, in.Entry, in.Firmware)
	if err != nil {
		return err
	}
	if id, _ := res.LastInsertId(); id%100 == 0 {
		_, _ = s.db.Exec(`DELETE FROM installs WHERE id <= ?`, id-MaxInstalls)
	}
	return nil
}

// Installs returns up to limit installs, newest first.
func (s *Store) Installs(limit int) ([]Install, error) {
	if limit <= 0 || limit > MaxInstalls {
		limit = 500
	}
	rows, err := s.db.Query(`SELECT id, ts, mac, ip, host, entry, firmware FROM installs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Install{}
	for rows.Next() {
		var in Install
		var ts int64
		if err := rows.Scan(&in.ID, &ts, &in.MAC, &in.IP, &in.Host, &in.Entry, &in.Firmware); err != nil {
			return nil, err
		}
		in.Time = time.UnixMilli(ts)
		out = append(out, in)
	}
	return out, rows.Err()
}
