package training

import (
	"context"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/ppicom/harbiz-mcp/internal/archive"
	"github.com/ppicom/harbiz-mcp/internal/harbiz"
)

type fake struct {
	code   int
	detail int
	empty  bool
	body   string
}

func (f *fake) RoundTrip(req *http.Request) (*http.Response, error) {
	code := f.code
	data := "{}"
	if req.Method != "GET" || req.Header.Get("Authorization") != "Bearer synthetic" {
		code = 403
	}
	if strings.HasSuffix(req.URL.Path, "/eventsByPeriodV2/") {
		data = `{"calEvents":[]}`
		if !f.empty && req.URL.Query().Get("startDay") <= "2025-01-06" && req.URL.Query().Get("endDay") >= "2025-01-06" {
			data = `{"calEvents":[{"_id":"a","date":"2025-01-06","title":"Fuerza","type":"workout"}]}`
		}
	} else {
		if f.detail != 0 {
			code = f.detail
		}
		b, _ := os.ReadFile("../harbiz/testdata/a.json")
		data = string(b)
		if f.body != "" {
			data = f.body
		}
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func TestSync(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", dir+"/token")
	os.WriteFile(dir+"/token", []byte(`{"authorization":"Bearer synthetic"}`), 0600)
	f := &fake{code: 200, detail: 404}
	newService := func() *Service {
		return &Service{&harbiz.Client{Transport: f, Dir: dir}, dir, func() time.Time { return time.Date(2025, 1, 12, 12, 0, 0, 0, time.UTC) }}
	}
	s := newService()
	ctx := t.Context()
	d := Dates{"2024-09-01", "2025-01-12"}
	report, err := s.Sync(ctx, d)
	if err != nil || report.Complete || report.Failed != 1 || len(report.Gaps) != 1 {
		t.Fatal(report, err)
	}
	f.detail = 0
	report, err = s.Sync(ctx, d)
	if err != nil || !report.Complete || report.New != 1 {
		t.Fatal(report, err)
	}
	report, err = s.Sync(ctx, d)
	if err != nil || report.Unchanged != 1 {
		t.Fatal(report, err)
	}
	f.empty = true
	f.detail = 404
	schedule, err := s.Schedule(ctx, Dates{})
	if err != nil || len(schedule.Archived) != 1 || len(schedule.Workouts) != 0 {
		t.Fatal(schedule, err)
	}
	if b, err := s.Session(ctx, "a"); err != nil || b.Source != "archive" {
		t.Fatal(err)
	}
	f.code = 503
	f.detail = 0
	s = newService()
	if b, err := s.Session(ctx, "a"); err != nil || b.Warning == "" {
		t.Fatal(err)
	}
	if a, err := s.Schedule(ctx, d); err != nil || a.Source != "archive" {
		t.Fatal(err)
	}
	f.code = 401
	if _, err := s.Session(ctx, "a"); err != harbiz.ErrAuth {
		t.Fatal("auth fallback")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Sync(cancelCtx, d); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestConfiguredBounds(t *testing.T) {
	t.Setenv("HARBIZ_SYNC_FROM", "")
	t.Setenv("HARBIZ_SYNC_TO", "")
	s := Service{}
	if _, err := s.Sync(t.Context(), Dates{}); err == nil {
		t.Fatal("unbounded import")
	}
	for _, d := range []Dates{{"2025-02-29", "2025-03-01"}, {"", "2025-01-01"}, {"2025-01-02", "2025-01-01"}} {
		if _, _, err := d.parse(); err == nil {
			t.Fatal("invalid range accepted")
		}
	}
}

func TestConfiguredSyncAndReadFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_SYNC_FROM", "2025-01-06")
	t.Setenv("HARBIZ_SYNC_TO", "2025-01-12")
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", dir+"/token")
	if err := os.WriteFile(dir+"/token", []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	f := &fake{code: 200}
	service := Service{Client: &harbiz.Client{Transport: f, Dir: dir}, Dir: dir, Now: time.Now}
	report, err := service.Sync(t.Context(), Dates{})
	if err != nil || !report.Complete || report.New != 1 {
		t.Fatal(report, err)
	}
	f.code = 429
	report, err = service.Sync(t.Context(), Dates{})
	if err != nil || report.Complete || len(report.Gaps) != 1 || report.Unchanged != 0 {
		t.Fatal("cache counted as live", report, err)
	}
}

func TestWeekUsesLocalCalendar(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		now  time.Time
		want Dates
	}{
		{time.Date(2026, 3, 29, 23, 30, 0, 0, zone), Dates{"2026-03-23", "2026-03-29"}},
		{time.Date(2026, 10, 25, 0, 30, 0, 0, zone), Dates{"2026-10-19", "2026-10-25"}},
		{time.Date(2026, 12, 28, 0, 0, 0, 0, zone), Dates{"2026-12-28", "2027-01-03"}},
	} {
		if got := Week(test.now); got != test.want {
			t.Fatal(got)
		}
	}
}

func TestMissingDates(t *testing.T) {
	d := Dates{"2025-01-01", "2025-01-31"}
	got := missingDates(d, []archive.Window{
		{From: "2024-12-01", To: "2025-01-05"},
		{From: "2025-01-02", To: "2025-01-04"},
		{From: "2025-01-07", To: "2025-01-15"},
		{From: "2025-01-16", To: "2025-01-30"},
	})
	if len(got) != 2 || got[0] != (Dates{"2025-01-06", "2025-01-06"}) || got[1] != (Dates{"2025-01-31", "2025-01-31"}) {
		t.Fatal(got)
	}
}

type delayedDetail struct {
	*fake
	started, release chan struct{}
}

func (d delayedDetail) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := d.fake.RoundTrip(req)
	close(d.started)
	<-d.release
	res.Body.Close()
	res.Body = io.NopCloser(strings.NewReader(`{"_id":"a","date":"2025-01-05","type":"workout","title":"Old","exercisesData":[{"type":"simple","exercises":[{"name":"Old","sets":"1","target":"2","rest":"0"}]}]}`))
	return res, err
}

func TestOlderRequestFinishesLast(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", dir+"/token")
	if err := os.WriteFile(dir+"/token", []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	delay := delayedDetail{&fake{code: 200}, make(chan struct{}), make(chan struct{})}
	f := &fake{code: 200}
	service := func(rt http.RoundTripper) *Service {
		return &Service{&harbiz.Client{Transport: rt, Dir: dir}, dir, time.Now}
	}
	a, b := service(delay), service(f)
	done := make(chan error, 1)
	go func() { _, err := a.Session(t.Context(), "a"); done <- err }()
	<-delay.started
	fresh, err := b.Session(t.Context(), "a")
	close(delay.release)
	if oldErr := <-done; oldErr != nil || err != nil {
		t.Fatal(oldErr, err)
	}
	f.code = 503
	got, err := b.Session(t.Context(), "a")
	if err != nil || got.Session.Title != fresh.Session.Title || got.Fetched != fresh.Fetched {
		t.Fatal("late request replaced newer prescription", err)
	}
}

func TestPartialResponsePreservesArchive(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", dir+"/token")
	if err := os.WriteFile(dir+"/token", []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	f := &fake{code: 200}
	service := Service{&harbiz.Client{Transport: f, Dir: dir}, dir, time.Now}
	original, err := service.Session(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	const exercise = `{"name":"Demo","sets":"1","target":"2","rest":"0"}`
	const simple = `{"type":"simple","exercises":[` + exercise + `]}`
	for _, items := range []string{
		strings.Replace(simple, `"sets":"1",`, "", 1),
		strings.Replace(simple, `"target":"2",`, "", 1),
		strings.Replace(simple, `"rest":"0"`, `"rest":null`, 1),
		`{"type":"block","block":{}},` + simple,
		`{"type":"superset","superSetData":{"rounds":2},"exercises":[]}`,
		`{"type":"superset","superSetData":{"rounds":0},"exercises":[` + exercise + `]}`,
		`{"type":"unknown"},` + simple,
		`{"type":"rest","rest":-1},` + simple,
		`{"type":"rest"},` + simple,
		`{"type":"rest","rest":30}`,
		strings.Replace(simple, `"rest":"0"`, `"video":true`, 1),
	} {
		f.body = `{"_id":"a","date":"2025-01-06","type":"workout","title":"Incomplete","exercisesData":[` + items + `]}`
		if _, err := service.Session(t.Context(), "a"); err != harbiz.ErrInvalid {
			t.Fatal("accepted incomplete prescription", err)
		}
	}
	f.code = 503
	got, err := service.Session(t.Context(), "a")
	if err != nil || got.Source != "archive" || got.Fetched != original.Fetched || !reflect.DeepEqual(got.Session, original.Session) {
		t.Fatal("lost original prescription", err)
	}
}

func TestCachedBriefSeparatesNewSummary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", dir+"/token")
	if err := os.WriteFile(dir+"/token", []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	f := &fake{code: 200}
	service := Service{&harbiz.Client{Transport: f, Dir: dir}, dir, time.Now}
	original, err := service.Session(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	moved := original.Session.Event
	moved.Day = "2025-01-08"
	moved.Title = "Replacement"
	const seen = "2099-01-01T00:00:00Z"
	if err := service.store().Schedule(t.Context(), moved.Day, moved.Day, []harbiz.Event{moved}, seen); err != nil {
		t.Fatal(err)
	}
	f.code = 503
	got, err := service.Session(t.Context(), "a")
	if err != nil || got.Summary == nil || got.Summary.Event != moved || got.Summary.Seen != seen || got.Session.Event != original.Session.Event || got.Fetched != original.Fetched || !strings.Contains(got.Warning, "newer") {
		t.Fatal("mixed schedule and prescription revisions", err)
	}
}
