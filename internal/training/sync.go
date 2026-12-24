package training

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
)

type Report struct {
	Dates
	Covered            []Dates `json:"covered"`
	Gaps               []Dates `json:"gaps"`
	New                int     `json:"new"`
	Changed            int     `json:"changed"`
	Unchanged          int     `json:"unchanged"`
	Failed             int     `json:"failedSessions"`
	HistoryBoundsKnown bool    `json:"historyBoundsKnown"`
	Complete           bool    `json:"rangeComplete"`
	Warning            string  `json:"warning,omitempty"`
}

func (s *Service) Sync(ctx context.Context, d Dates) (Report, error) {
	if d == (Dates{}) {
		d = Dates{os.Getenv("HARBIZ_SYNC_FROM"), os.Getenv("HARBIZ_SYNC_TO")}
		if d.From == "" || d.To == "" {
			return Report{}, errors.New("set HARBIZ_SYNC_FROM and HARBIZ_SYNC_TO or specify both dates")
		}
	}
	first, last, err := d.parse()
	if err != nil {
		return Report{}, err
	}
	report := Report{Dates: d, Covered: []Dates{}, Gaps: []Dates{}}
	seen := map[string]bool{}
	for start := first; !start.After(last); start = start.AddDate(0, 0, 28) {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		end := start.AddDate(0, 0, 27)
		if last.Before(end) {
			end = last
		}
		window := Dates{day(start), day(end)}
		err := s.importWindow(ctx, window, &report, seen)
		if err == nil {
			report.Covered = append(report.Covered, window)
			continue
		}
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		report.Warning = err.Error()
		if !skippable(err) {
			report.Gaps = append(report.Gaps, Dates{window.From, d.To})
			return report, nil
		}
		report.Gaps = append(report.Gaps, window)
	}
	report.Complete = len(report.Gaps) == 0
	return report, nil
}

func skippable(err error) bool { return err == harbiz.ErrMissing || err == harbiz.ErrInvalid }

func (s *Service) importWindow(ctx context.Context, window Dates, r *Report, seen map[string]bool) error {
	started := s.Now().UTC().Format(time.RFC3339Nano)
	events, err := s.Client.Schedule(ctx, window.From, window.To)
	if err != nil {
		return err
	}
	var gap error
	for _, event := range events {
		if seen[event.ID] {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		_, status, err := s.fetch(ctx, event.ID)
		if err != nil {
			r.Failed++
			if !skippable(err) {
				return err
			}
			gap = err
			continue
		}
		seen[event.ID] = true
		switch status {
		case "new":
			r.New++
		case "changed":
			r.Changed++
		case "unchanged":
			r.Unchanged++
		}
	}
	if gap != nil {
		return gap
	}
	return s.store().Schedule(ctx, window.From, window.To, nil, started)
}
