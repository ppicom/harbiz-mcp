package archive

import (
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
