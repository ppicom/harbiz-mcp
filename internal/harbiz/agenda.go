package harbiz

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Event struct {
	ID        string `json:"_id"`
	Day       string `json:"date"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Completed bool   `json:"completed"`
}

type Session struct {
	Event
	Description string `json:"description,omitempty"`
	Items       []Item `json:"exercisesData"`
}

type Item struct {
	Type  string `json:"type"`
	Rest  *int   `json:"rest,omitempty"`
	Block *struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"block,omitempty"`
	Group *struct {
		Rounds int    `json:"rounds"`
		Title  string `json:"title"`
	} `json:"superSetData,omitempty"`
	Exercises []Exercise `json:"exercises,omitempty"`
}

type Exercise struct {
	Name         string   `json:"name"`
	Sets         string   `json:"sets"`
	Target       string   `json:"target"`
	Rest         string   `json:"rest"`
	Notes        string   `json:"notes,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	Video        string   `json:"video,omitempty"`
	Image        string   `json:"image,omitempty"`
	Images       []string `json:"newImages,omitempty"`
}

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

func (e *Event) normalize() bool {
	e.Day, _, _ = strings.Cut(e.Day, "T")
	_, err := time.Parse(time.DateOnly, e.Day)
	return err == nil && validID.MatchString(e.ID) && e.Type == "workout" && strings.TrimSpace(e.Title) != ""
}

func (c *Client) Schedule(ctx context.Context, from, to string) ([]Event, error) {
	first, a := time.Parse(time.DateOnly, from)
	last, b := time.Parse(time.DateOnly, to)
	if a != nil || b != nil || last.Before(first) {
		return nil, ErrInvalid
	}
	var data struct {
		Events []Event `json:"calEvents"`
	}
	path := "/agenda/eventsByPeriodV2/?startDay=" + from + "&endDay=" + to
	unique := make(map[string]Event)
	err := c.read(ctx, path, &data, func() bool {
		if data.Events == nil {
			return false
		}

		for _, event := range data.Events {
			if event.Type == "" {
				return false
			}
			if event.Type != "workout" {
				continue
			}
			if !event.normalize() {
				return false
			}
			if event.Day < from || event.Day > to {
				continue
			}
			if prior, ok := unique[event.ID]; ok && prior != event {
				return false
			}
			unique[event.ID] = event
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(unique))
	for _, event := range unique {
		events = append(events, event)
	}
	slices.SortFunc(events, func(a, b Event) int { return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.ID, b.ID)) })
	return events, nil
}

func (i Item) valid() bool {
	switch i.Type {
	case "rest":
		return i.Rest != nil && *i.Rest >= 0 && len(i.Exercises) == 0
	case "block":
		return i.Block != nil && (strings.TrimSpace(i.Block.Title) != "" || strings.TrimSpace(i.Block.Description) != "")
	case "simple":
		if len(i.Exercises) != 1 {
			return false
		}
	case "superset":
		if i.Group == nil || i.Group.Rounds < 1 || len(i.Exercises) < 1 {
			return false
		}
	default:
		return false
	}
	for _, exercise := range i.Exercises {
		if strings.TrimSpace(exercise.Name) == "" || strings.TrimSpace(exercise.Sets) == "" {
			return false
		}
	}
	return true
}

func (c *Client) Session(ctx context.Context, id string) (Session, error) {
	if !validID.MatchString(id) {
		return Session{}, ErrInvalid
	}
	var result Session
	err := c.read(ctx, "/agenda/"+id+"?allDetails=true", &result, func() bool { return result.valid(id) })
	if err != nil {
		return Session{}, err
	}
	return result, nil
}

func (result *Session) valid(id string) bool {
	if result.ID != id || !result.normalize() || result.Items == nil {
		return false
	}
	hasExercise := false
	for _, item := range result.Items {
		hasExercise = hasExercise || item.Type == "simple" || item.Type == "superset"
		if !item.valid() {
			return false
		}
	}
	return hasExercise
}

func (e *Exercise) UnmarshalJSON(data []byte) error {
	type plain Exercise
	var value plain
	fields := struct {
		*plain
		Target *string         `json:"target"`
		Rest   *string         `json:"rest"`
		Video  json.RawMessage `json:"video"`
	}{plain: &value, Rest: new(string)}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields.Target == nil || fields.Rest == nil {
		return ErrInvalid
	}
	value.Target, value.Rest = *fields.Target, *fields.Rest
	if len(fields.Video) > 0 && string(fields.Video) != "false" {
		if err := json.Unmarshal(fields.Video, &value.Video); err != nil {
			return err
		}
	}
	*e = Exercise(value)
	return nil
}
