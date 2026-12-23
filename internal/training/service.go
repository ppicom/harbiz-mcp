package training

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ppicom/harbiz-mcp/internal/archive"
	"github.com/ppicom/harbiz-mcp/internal/harbiz"
)

type Service struct {
	Client *harbiz.Client
	Dir    string
	Now    func() time.Time
}

type Dates struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

func day(t time.Time) string { return t.Format(time.DateOnly) }
func (d Dates) parse() (time.Time, time.Time, error) {
	start, e := time.Parse(time.DateOnly, d.From)
	end, f := time.Parse(time.DateOnly, d.To)
	if e != nil || f != nil || start.After(end) {
		return start, end, errors.New("supply both dates in YYYY-MM-DD order")
	}
	return start, end, nil
}

type Schedule struct {
	Dates
	Source   string           `json:"source"`
	Workouts []harbiz.Event   `json:"workouts"`
	Archived []archive.Row    `json:"archived,omitempty"`
	Gaps     []Dates          `json:"gaps,omitempty"`
	Coverage []archive.Window `json:"cachedRanges,omitempty"`
	Warning  string           `json:"warning,omitempty"`
	Fetched  string           `json:"fetched,omitempty"`
}
type Brief struct {
	Summary *archive.Row   `json:"summary,omitempty"`
	Session harbiz.Session `json:"session"`
	Source  string         `json:"source"`
	Fetched string         `json:"fetched"`
	Warning string         `json:"warning,omitempty"`
}

func (s *Service) store() archive.Store {
	return archive.Store{Dir: s.Dir, Key: s.Client.ArchiveKey()}
}
func unavailable(err error) bool {
	return errors.Is(err, harbiz.ErrUnavailable) || errors.Is(err, harbiz.ErrLimit)
}
func Week(now time.Time) Dates {
	first := now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7))
	return Dates{day(first), day(first.AddDate(0, 0, 6))}
}

func (s *Service) Schedule(ctx context.Context, d Dates) (Schedule, error) {
	now := s.Now()
	if d == (Dates{}) {
		d = Week(now)
	}
	if _, _, err := d.parse(); err != nil {
		return Schedule{}, err
	}
	events, err := s.Client.Schedule(ctx, d.From, d.To)
	if unavailable(err) {
		return s.cachedSchedule(ctx, d, err)
	}
	if err != nil {
		return Schedule{}, err
	}
	out := Schedule{Dates: d, Workouts: events, Source: "Harbiz", Fetched: now.UTC().Format(time.RFC3339Nano)}
	db := s.store()
	if err := db.Schedule(ctx, d.From, d.To, events, out.Fetched); err != nil {
		out.Warning = err.Error() + ". Showing live data only."
		return out, ctx.Err()
	}
	if d.From >= day(now) {
		return out, nil
	}
	history, err := db.History(ctx, d.From, d.To)
	if err != nil {
		out.Warning = "Archive unavailable. Showing live data only."
		return out, ctx.Err()
	}
	live := make(map[string]bool, len(events))
	for _, event := range events {
		live[event.ID] = true
	}
	for _, row := range history.Rows {
		if row.Event.Day < day(now) && !live[row.Event.ID] {
			out.Archived = append(out.Archived, row)
		}
	}
	return out, nil
}

func (s *Service) cachedSchedule(ctx context.Context, d Dates, cause error) (Schedule, error) {
	h, err := s.store().History(ctx, d.From, d.To)
	if errors.Is(err, archive.ErrOwner) {
		return Schedule{}, err
	}
	if err != nil || len(h.Rows)+len(h.Coverage) == 0 {
		return Schedule{}, fmt.Errorf("%w. No cached schedule for these dates", cause)
	}
	return Schedule{
		Dates: d, Workouts: []harbiz.Event{}, Source: "archive", Archived: h.Rows, Coverage: h.Coverage, Gaps: missingDates(d, h.Coverage),
		Warning: cause.Error() + ". Cached dates can be incomplete or out of date.",
	}, nil
}

func (s *Service) Session(ctx context.Context, id string) (Brief, error) {
	brief, _, err := s.fetch(ctx, id)
	if errors.Is(err, archive.ErrOwner) {
		brief.Warning = err.Error()
		return brief, nil
	}
	if errors.Is(err, archive.ErrStore) {
		brief.Warning = "Could not save prescription"
		return brief, nil
	}
	if !unavailable(err) && err != harbiz.ErrMissing {
		return brief, err
	}
	cached, readErr := s.store().Load(ctx, id)
	if errors.Is(readErr, archive.ErrOwner) {
		return Brief{}, readErr
	}
	if readErr != nil {
		return Brief{}, fmt.Errorf("%w. No cached prescription available", err)
	}
	warning := err.Error() + ". Archived prescription may be outdated."
	if cached.Summary.Seen != cached.Fetched || cached.Summary.Event != cached.Event {
		warning += " The schedule was refreshed separately. Its summary may be newer than the prescription. Use the summary for the latest known date and completion status."
	}
	return Brief{Session: cached.Session, Summary: &cached.Summary, Source: "archive", Fetched: cached.Fetched, Warning: warning}, nil
}

func (s *Service) fetch(ctx context.Context, id string) (Brief, string, error) {
	started := s.Now().UTC().Format(time.RFC3339Nano)
	detail, err := s.Client.Session(ctx, id)
	if err != nil {
		return Brief{}, "", err
	}
	b := Brief{Session: detail, Source: "Harbiz", Fetched: started}
	status, err := s.store().Save(ctx, detail, b.Fetched)
	return b, status, err
}

func missingDates(d Dates, coverage []archive.Window) []Dates {
	next, last, _ := d.parse()
	var gaps []Dates
	for _, w := range coverage {
		start, end, err := (Dates{w.From, w.To}).parse()
		if err != nil || end.Before(next) || start.After(last) {
			continue
		}
		if start.After(next) {
			gaps = append(gaps, Dates{day(next), day(start.AddDate(0, 0, -1))})
		}
		next = end.AddDate(0, 0, 1)
	}
	if !next.After(last) {
		gaps = append(gaps, Dates{day(next), d.To})
	}
	return gaps
}
