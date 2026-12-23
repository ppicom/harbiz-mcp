package archive

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
	"github.com/ppicom/harbiz-mcp/internal/private"
)

type Store struct{ Dir, Key string }
type Row struct {
	Event harbiz.Event `json:"event"`
	Seen  string       `json:"seen"`
}
type Window struct{ From, To, Seen string }
type History struct {
	Rows     []Row
	Coverage []Window
}

var ErrOwner = errors.New("cannot verify archive ownership. Keep the original database and check the account backup")

var ErrStore = errors.New("archive unavailable. Check disk space and private directory permissions")

const setup = `
CREATE TABLE IF NOT EXISTS owner(singleton INTEGER PRIMARY KEY CHECK(singleton=1), account TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(
 id TEXT PRIMARY KEY, day TEXT, summary TEXT, seen TEXT, detail TEXT, fetched TEXT
);
CREATE INDEX IF NOT EXISTS by_day ON sessions(day);
CREATE TABLE IF NOT EXISTS coverage(first TEXT,last TEXT,seen TEXT,PRIMARY KEY(first,last));
`

func (s Store) transaction(ctx context.Context, run func(*sql.Tx) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s.Key == "" || filepath.Base(s.Key) != s.Key || private.Directory(s.Dir) != nil {
		return ErrStore
	}
	path, err := filepath.Abs(filepath.Join(s.Dir, s.Key+".sqlite"))
	if err != nil {
		return ErrStore
	}
	if private.EnsureFile(path) != nil {
		return ErrStore
	}
	filename := filepath.ToSlash(path)
	if filename[0] != '/' {
		filename = "/" + filename
	}
	uri := url.URL{Scheme: "file", Path: filename, RawQuery: "_pragma=busy_timeout(5000)&_txlock=immediate"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return ErrStore
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ErrStore
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, setup); err != nil {
		return ErrStore
	}
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO owner(singleton,account)
 SELECT 1,? WHERE NOT EXISTS (SELECT 1 FROM sessions) AND NOT EXISTS (SELECT 1 FROM coverage)`, s.Key); err != nil {
		return ErrStore
	}
	var owner string
	if tx.QueryRowContext(ctx, "SELECT account FROM owner WHERE singleton=1").Scan(&owner) != nil || owner != s.Key {
		return ErrOwner
	}
	if err = run(tx); err == nil {
		err = tx.Commit()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return ErrStore
	}
	return nil
}

func summary(ctx context.Context, tx *sql.Tx, event harbiz.Event, now string) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sessions(id,day,summary,seen) VALUES(?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET day=excluded.day,summary=excluded.summary,seen=excluded.seen
 WHERE rtrim(excluded.seen,'Z') >= rtrim(sessions.seen,'Z')`, event.ID, event.Day, string(data), now)
	return err
}

func (s Store) Schedule(ctx context.Context, from, to string, events []harbiz.Event, now string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		for _, e := range events {
			if err := summary(ctx, tx, e, now); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO coverage(first,last,seen) VALUES(?,?,?)
 ON CONFLICT(first,last) DO UPDATE SET seen=excluded.seen
 WHERE rtrim(excluded.seen,'Z') >= rtrim(coverage.seen,'Z')`, from, to, now)
		return err
	})
}

var imageURL = regexp.MustCompile(`^https://manolito[.]harbiz[.]io/api/media/images/([a-zA-Z0-9_-]+/[^/]+)/[0-9]{10}/[a-fA-F0-9]{64}$`)

func prescription(data []byte) string {
	var d harbiz.Session
	if json.Unmarshal(data, &d) != nil {
		return string(data)
	}
	d.Completed = false
	for _, item := range d.Items {
		for i := range item.Exercises {
			e := &item.Exercises[i]
			e.Image = imageURL.ReplaceAllString(e.Image, "harbiz-image:$1")
			for j, link := range e.Images {
				e.Images[j] = imageURL.ReplaceAllString(link, "harbiz-image:$1")
			}
		}
	}
	normalized, _ := json.Marshal(d)
	return string(normalized)
}

func (s Store) Save(ctx context.Context, d harbiz.Session, now string) (string, error) {
	var status string
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		if err := summary(ctx, tx, d.Event, now); err != nil {
			return err
		}
		data, err := json.Marshal(d)
		if err != nil {
			return err
		}
		var previous []byte
		var fetched sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT detail,fetched FROM sessions WHERE id=?", d.ID).Scan(&previous, &fetched); err != nil {
			return err
		}
		if fetched.Valid && strings.TrimSuffix(fetched.String, "Z") > strings.TrimSuffix(now, "Z") {
			status = "unchanged"
			return nil
		}
		switch {
		case previous == nil:
			status = "new"
		case prescription(previous) == prescription(data):
			status = "unchanged"
		default:
			status = "changed"
		}
		_, err = tx.ExecContext(ctx, "UPDATE sessions SET detail=?,fetched=? WHERE id=?", string(data), now, d.ID)
		return err
	})
	return status, err
}

func (s Store) History(ctx context.Context, from, to string) (History, error) {
	var h History
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT summary,seen FROM sessions WHERE day BETWEEN ? AND ? ORDER BY day,id", from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Row
			var data []byte
			if rows.Scan(&data, &r.Seen) != nil || json.Unmarshal(data, &r.Event) != nil {
				return ErrStore
			}
			h.Rows = append(h.Rows, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		ranges, err := tx.QueryContext(ctx, "SELECT first,last,seen FROM coverage WHERE first<=? AND last>=? ORDER BY first,last", to, from)
		if err != nil {
			return err
		}
		defer ranges.Close()
		for ranges.Next() {
			var w Window
			if err := ranges.Scan(&w.From, &w.To, &w.Seen); err != nil {
				return err
			}
			h.Coverage = append(h.Coverage, w)
		}
		return ranges.Err()
	})
	return h, err
}

type CachedSession struct {
	harbiz.Session
	Fetched string
	Summary Row
}

func (s Store) Load(ctx context.Context, id string) (CachedSession, error) {
	var d CachedSession
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var detail, header []byte
		err := tx.QueryRowContext(ctx, "SELECT detail,fetched,summary,seen FROM sessions WHERE id=? AND detail IS NOT NULL", id).Scan(&detail, &d.Fetched, &header, &d.Summary.Seen)
		if err != nil || json.Unmarshal(detail, &d.Session) != nil || json.Unmarshal(header, &d.Summary.Event) != nil || d.ID != id || d.Summary.Event.ID != id {
			return ErrStore
		}
		return nil
	})
	return d, err
}
