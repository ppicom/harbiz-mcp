package harbiz

import (
	"encoding/json"
	"os"
	"reflect"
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

func TestWorkoutVariants(t *testing.T) {
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	const exercise = `{"name":"Demo","sets":"1","target":"2","rest":"0","video":"https://example.org/demo"}`
	const simple = `{"type":"simple","exercises":[` + exercise + `]}`
	for name, items := range map[string]string{
		"empty target":    strings.Replace(simple, `"target":"2"`, `"target":""`, 1),
		"omitted rest":    strings.Replace(simple, `"rest":"0",`, "", 1),
		"no video":        strings.Replace(simple, `"https://example.org/demo"`, "false", 1),
		"single superset": `{"type":"superset","superSetData":{"rounds":3},"exercises":[` + exercise + `]}`,
		"standalone rest": simple + `,{"type":"rest","rest":45},` + simple,
	} {
		t.Run(name, func(t *testing.T) {
			c := Client{token: "demo", Transport: replay{"GET /api/agenda/a?allDetails=true": `{"_id":"a","date":"2025-01-06","title":"A","type":"workout","exercisesData":[` + items + `]}`}}
			s, err := c.Session(t.Context(), "a")
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(s.Items)
			if err != nil {
				t.Fatal(err)
			}
			var saved []Item
			if err := json.Unmarshal(b, &saved); err != nil || !reflect.DeepEqual(saved, s.Items) {
				t.Fatalf("round trip changed the prescription: %v", err)
			}
			first := saved[0]
			actual := first.Exercises[0]
			want := Exercise{Name: "Demo", Sets: "1", Target: "2", Rest: "0", Video: "https://example.org/demo"}
			switch name {
			case "empty target":
				want.Target = ""
			case "omitted rest":
				want.Rest = ""
			case "no video":
				want.Video = ""
			case "single superset":
				if first.Type != "superset" || first.Group == nil || first.Group.Rounds != 3 {
					t.Fatal("lost superset rounds")
				}
			case "standalone rest":
				if len(saved) != 3 || saved[1].Type != "rest" || saved[1].Rest == nil || *saved[1].Rest != 45 || !reflect.DeepEqual(first, saved[2]) {
					t.Fatal("lost rest interval or item order")
				}
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("got %+v, want %+v", actual, want)
			}
		})
	}
}
