package harbiz

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type replay map[string]string

func (r replay) RoundTrip(req *http.Request) (*http.Response, error) {
	key := req.Method + " " + req.URL.RequestURI()
	body, ok := r[key]
	if !ok || req.URL.Host != "manolito.harbiz.io" {
		return nil, errors.New("unexpected request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

const week = "/agenda/eventsByPeriodV2/?startDay=2025-01-06&endDay=2025-01-13"

func TestReplay(t *testing.T) {
	r := replay{"GET /api" + week: `{"calEvents":[]}`}
	var out map[string]any
	if err := request(t.Context(), r, week, "fake", nil, &out); err != nil || out["calEvents"] == nil {
		t.Fatal("missing schedule")
	}
	if request(t.Context(), r, "/unexpected", "", nil, &out) != ErrUnavailable {
		t.Fatal("unmatched request accepted")
	}
}

func TestRejectTrainingWrites(t *testing.T) {
	if request(t.Context(), replay{}, "/agenda/a", "", struct{}{}, nil) != ErrInvalid {
		t.Fatal("unexpected training write")
	}
}
