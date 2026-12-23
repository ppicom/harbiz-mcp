package archive

import (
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
	got, when, err := s.Load(ctx, d.ID)
	if err != nil || when != "first" || got.Description != "updated" || got.Day != d.Day {
		t.Fatal(got, err)
	}
	s.Key = "two"
	if _, _, err = s.Load(ctx, d.ID); err == nil {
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
		saved, _, err := store.Load(t.Context(), "a")
		if err != nil || saved.Items[0].Exercises[0].Image != link {
			t.Fatal("stale image")
		}
	}
}
