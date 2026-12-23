package archive

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
)

func TestPreserve(t *testing.T) {
	ctx := t.Context()
	s := Store{t.TempDir(), "one"}
	d := harbiz.Session{Event: harbiz.Event{ID: "a", Day: "2025-01-02", Title: "x'\n.quit"}}
	for _, want := range []string{"new", "unchanged", "changed"} {
		if want == "changed" {
			d.Description = "updated"
		}
		if got, err := s.Save(ctx, d, "first"); got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	d.Day = "2025-01-03"
	if err := s.Schedule(ctx, d.Day, d.Day, []harbiz.Event{d.Event}, "second"); err != nil {
		t.Fatal(err)
	}
	if err := s.Schedule(ctx, d.Day, d.Day, nil, "third"); err != nil {
		t.Fatal(err)
	}
	h, err := s.History(ctx, "2025-01-01", d.Day)
	if err != nil || len(h.Rows) != 1 || len(h.Coverage) != 1 || h.Rows[0].Seen != "second" {
		t.Fatal(h, err)
	}
	got, err := s.Load(ctx, d.ID)
	if err != nil || got.Fetched != "first" || got.Description != "updated" || got.Day != "2025-01-02" || got.Summary.Event.Day != d.Day || got.Summary.Seen != "second" {
		t.Fatal(got, err)
	}
	s.Key = "two"
	if _, err = s.Load(ctx, d.ID); err == nil {
		t.Fatal("account leak")
	}
}

func TestRefreshImageLinks(t *testing.T) {
	store := Store{t.TempDir(), "one"}
	d := harbiz.Session{Event: harbiz.Event{ID: "a"}, Items: []harbiz.Item{{Exercises: []harbiz.Exercise{{Name: "Demo"}}}}}
	for i, status := range []string{"new", "unchanged", "changed"} {
		id := "demo"
		if i == 2 {
			id = "another"
		}
		link := "https://manolito.harbiz.io/api/media/images/" + id + "/original/123456789" + strconv.Itoa(i) + "/" + strings.Repeat("a", 64)
		e := &d.Items[0].Exercises[0]
		e.Image, e.Images = link, []string{link}
		if got, err := store.Save(t.Context(), d, "now"); err != nil || got != status {
			t.Fatal(got, err)
		}
		saved, err := store.Load(t.Context(), "a")
		if err != nil || saved.Items[0].Exercises[0].Image != link {
			t.Fatal("stale image")
		}
	}
}

func TestMisplacedDatabase(t *testing.T) {
	dir := t.TempDir()
	a, b := Store{dir, "a"}, Store{dir, "b"}
	ctx := t.Context()
	session := harbiz.Session{Event: harbiz.Event{ID: "shared", Title: "original"}}
	if _, err := a.Save(ctx, session, "first"); err != nil {
		t.Fatal(err)
	}
	move := func(from, to string) {
		if err := os.Rename(filepath.Join(dir, from+".sqlite"), filepath.Join(dir, to+".sqlite")); err != nil {
			t.Fatal(err)
		}
	}
	move("a", "b")
	if _, err := b.Load(ctx, "shared"); err == nil {
		t.Fatal("read foreign prescription")
	}
	if _, err := b.History(ctx, "", "z"); err == nil {
		t.Fatal("read foreign schedule")
	}
	session.Title = "replacement"
	if _, err := b.Save(ctx, session, "second"); err == nil {
		t.Fatal("modified foreign prescription")
	}
	if err := b.Schedule(ctx, "", "z", nil, "second"); err == nil {
		t.Fatal("modified foreign coverage")
	}
	move("b", "a")
	if d, err := a.Load(ctx, "shared"); err != nil || d.Title != "original" {
		t.Fatal("original archive changed")
	}
}

func TestOutOfOrderWrites(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cli, server := Store{dir, "shared"}, Store{dir, "shared"}
	old := harbiz.Session{Event: harbiz.Event{ID: "a", Day: "2025-01-01"}, Description: "old"}
	newer := old
	newer.Day = "2025-01-02"
	newer.Description = "new"
	const first = "2025-01-01T10:00:00Z"
	const second = "2025-01-01T10:00:00.01Z"
	const third = "2025-01-01T10:00:00.011Z"
	if _, err := server.Save(ctx, newer, second); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Save(ctx, old, first); err != nil {
		t.Fatal(err)
	}
	if err := server.Schedule(ctx, old.Day, newer.Day, []harbiz.Event{newer.Event}, third); err != nil {
		t.Fatal(err)
	}
	if err := cli.Schedule(ctx, old.Day, newer.Day, []harbiz.Event{old.Event}, first); err != nil {
		t.Fatal(err)
	}
	got, err := server.Load(ctx, "a")
	if err != nil || got.Description != "new" || got.Fetched != second {
		t.Fatal("late detail overwrote a newer response")
	}
	h, err := cli.History(ctx, old.Day, newer.Day)
	if err != nil || len(h.Rows) != 1 || h.Rows[0].Event.Day != newer.Day || h.Rows[0].Seen != third || len(h.Coverage) != 1 || h.Coverage[0].Seen != third {
		t.Fatal("late summary rolled back a move or coverage")
	}
}

func TestRestoredArchivePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes")
	}
	dir := t.TempDir()
	s := Store{dir, "test"}
	path := filepath.Join(dir, "test.sqlite")
	if _, err := s.History(t.Context(), "", "z"); err != nil {
		t.Fatal(err)
	}
	if os.Chmod(dir, 0755) != nil || os.Chmod(path, 0644) != nil {
		t.Fatal("setup failed")
	}
	if _, err := s.History(t.Context(), "", "z"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{dir: 0700, path: 0600} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Fatal("unsafe archive permissions")
		}
	}
}

func TestCompletionDoesNotChangePrescription(t *testing.T) {
	store := Store{t.TempDir(), "one"}
	ctx := t.Context()
	session := harbiz.Session{Event: harbiz.Event{ID: "a", Day: "2025-01-01"}, Description: "Original"}
	if status, err := store.Save(ctx, session, "first"); err != nil || status != "new" {
		t.Fatal(status, err)
	}
	session.Completed = true
	if status, err := store.Save(ctx, session, "second"); err != nil || status != "unchanged" {
		t.Fatal(status, err)
	}
	cached, err := store.Load(ctx, session.ID)
	if err != nil || !cached.Completed || !cached.Summary.Event.Completed || cached.Fetched != "second" {
		t.Fatal("completion did not refresh")
	}
	session.Description = "Changed"
	if status, err := store.Save(ctx, session, "third"); err != nil || status != "changed" {
		t.Fatal(status, err)
	}
}

func TestUnownedArchiveRemainsIntact(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "one.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE sessions(id TEXT PRIMARY KEY,day TEXT,summary TEXT,seen TEXT,detail TEXT,fetched TEXT);
 INSERT INTO sessions(id,detail) VALUES('a','original')`); err != nil {
		t.Fatal(err)
	}
	store := Store{Dir: dir, Key: "one"}
	if _, err := store.Save(t.Context(), harbiz.Session{Event: harbiz.Event{ID: "a"}}, "now"); err != ErrOwner {
		t.Fatal(err)
	}
	var detail string
	if err := db.QueryRow("SELECT detail FROM sessions WHERE id='a'").Scan(&detail); err != nil || detail != "original" {
		t.Fatal("unowned archive changed", err)
	}
}
