package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
	"github.com/ppicom/harbiz-mcp/internal/training"
)

type recorder struct {
	dir   string
	count int
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "manolito.harbiz.io" || !strings.HasPrefix(req.URL.Path, "/api/agenda/") {
		return nil, errors.New("only secure agenda reads allowed")
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil || res.StatusCode != http.StatusOK {
		return res, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, harbiz.MaxResponse+1))
	if err != nil || len(data) > harbiz.MaxResponse || !json.Valid(data) {
		return nil, harbiz.ErrInvalid
	}
	file := filepath.Join(r.dir, fmt.Sprintf("%03d.json", r.count))
	if err := os.WriteFile(file, data, 0600); err != nil {
		return nil, err
	}
	r.count++
	res.Body = io.NopCloser(bytes.NewReader(data))
	return res, nil
}

func main() {
	if err := record(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func record(ctx context.Context) error {
	if os.Getenv("HARBIZ_TOKEN_FILE") == "" {
		return harbiz.ErrSetup
	}
	os.Unsetenv("HARBIZ_EMAIL")
	os.Unsetenv("HARBIZ_PASSWORD")
	from := os.Getenv("RECORD_FROM")
	if from == "" {
		from = training.Week(time.Now()).From
	}
	first, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return errors.New("use YYYY-MM-DD for RECORD_FROM")
	}
	if os.MkdirAll(".secrets", 0700) != nil {
		return errors.New("private directory unavailable")
	}
	dir, err := os.MkdirTemp(".secrets", "record-")
	if err != nil {
		return errors.New("cannot create recording directory")
	}
	transport := &recorder{dir: dir}
	c := harbiz.Client{Transport: transport}
	events, err := c.Schedule(ctx, from, first.AddDate(0, 0, 6).Format(time.DateOnly))
	if err != nil {
		return err
	}
	for _, event := range events {
		if _, err := c.Session(ctx, event.ID); err != nil {
			return err
		}
	}
	if err := synthesise(dir, first, transport.count); err != nil {
		return err
	}
	fmt.Printf("Verified agenda and %d prescriptions. Review synthetic candidates in %s/candidates.\n", len(events), dir)
	return nil
}
