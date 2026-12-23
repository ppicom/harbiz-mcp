package harbiz

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAgenda(t *testing.T) {
	c := &Client{token: "demo"}
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	verify := func(schedule, detail []byte, id string) {
		c.Transport = replay{"GET /api" + week: string(schedule), "GET /api/agenda/" + id + "?allDetails=true": string(detail)}
		s, err := c.Session(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(s)
		if strings.Contains(string(b), "omit-me") {
			t.Fatal("leaked results")
		}
	}
	w, _ := os.ReadFile("testdata/week.json")
	d, _ := os.ReadFile("testdata/a.json")
	verify(w, d, "a")
	events, err := c.Schedule(t.Context(), "2025-01-06", "2025-01-12")
	if err != nil || len(events) != 2 || events[0].ID != "a" || events[1].Day != "2025-01-12" {
		t.Fatal("bad schedule")
	}
	if _, err = c.Session(t.Context(), "../user"); err != ErrInvalid {
		t.Fatal("accepted invalid id")
	}

}

func TestScheduleBoundaries(t *testing.T) {
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	const event = `{"_id":"a","type":"workout","title":"A","date":"2025-01-12"}`
	extra := strings.ReplaceAll(event, "2025-01-12", "2025-01-13")
	r := replay{"GET /api" + week: `{"calEvents":[` + event + "," + event + "," + extra + "]}"}
	c := Client{token: "demo", Transport: r}
	events, err := c.Schedule(t.Context(), "2025-01-06", "2025-01-12")
	if err != nil || len(events) != 1 {
		t.Fatal("wrong number of sessions", err)
	}
}

func TestRejectIncompleteDetails(t *testing.T) {
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	for _, items := range []string{"[]", "null", `[{"type":"block","block":{}}]`, `[{"type":"simple","exercises":[{}]}]`} {
		c := Client{token: "demo", Transport: replay{"GET /api/agenda/a?allDetails=true": `{"_id":"a","date":"2025-01-06","title":"A","type":"workout","exercisesData":` + items + "}"}}
		if _, err := c.Session(t.Context(), "a"); err != ErrInvalid {
			t.Fatal("accepted incomplete prescription")
		}
	}
}
