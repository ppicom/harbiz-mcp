package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ppicom/harbiz-mcp/internal/harbiz"
	"github.com/ppicom/harbiz-mcp/internal/training"
)

type fixtures struct{}

func (fixtures) RoundTrip(req *http.Request) (*http.Response, error) {
	file := ""
	if req.Method != "GET" {
		return nil, fmt.Errorf("unexpected method")
	}
	switch req.URL.RequestURI() {
	case "/api/agenda/eventsByPeriodV2/?startDay=2025-01-06&endDay=2025-01-12":
		file = "week"
	case "/api/agenda/a?allDetails=true":
		file = "a"
	case "/api/agenda/b?allDetails=true":
		file = "b"
	default:
		return nil, fmt.Errorf("unexpected path")
	}
	body, err := os.Open("../../internal/harbiz/testdata/" + file + ".json")
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: body}, nil
}

func TestServerProcess(t *testing.T) {
	dir := os.Getenv("TEST_HARBIZ_DIR")
	if dir == "" {
		return
	}
	service := &training.Service{
		Client: &harbiz.Client{Transport: fixtures{}, Dir: dir}, Dir: dir,
		Now: func() time.Time { return time.Date(2025, 1, 7, 10, 0, 0, 0, time.UTC) },
	}
	if serve(context.Background(), service) != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestStdio(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerProcess$")
	cmd.Env = append(os.Environ(), "TEST_HARBIZ_DIR="+dir, "HARBIZ_EMAIL=", "HARBIZ_PASSWORD=", "HARBIZ_TOKEN_FILE=")
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatal(err)
	}
	for _, name := range []string{"get_schedule", "get_session", "sync_sessions"} {
		args := map[string]string{}
		if name == "get_session" {
			args["id"] = "a"
		}
		if name == "sync_sessions" {
			args["from"] = "2025-01-06"
			args["to"] = "2025-01-12"
		}
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatal(name, result.Content[0].(*mcp.TextContent).Text)
		}
		data, err := json.MarshalIndent(result.StructuredContent, "", "  ")
		if err != nil || string(data) == "null" || strings.Contains(string(data), "omit-me") {
			t.Fatal("unexpected output")
		}
		file := "testdata/" + name + ".json"
		data = append(data, '\n')
		if os.Getenv("UPDATE_SNAPSHOTS") == "1" {
			if err := os.WriteFile(file, data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		expected, err := os.ReadFile(file)
		if err != nil || string(data) != string(expected) {
			t.Fatalf("%s changed. Review before running make snapshots", name)
		}
	}
}

func TestSyncCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", "")
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte(`{"authorization":"Bearer synthetic"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := &training.Service{Client: &harbiz.Client{Transport: fixtures{}, Dir: dir}, Dir: dir, Now: time.Now}
	for i := range 2 {
		var out strings.Builder
		err := syncCommand(t.Context(), s, []string{"--from", "2025-01-06", "--to", "2025-01-12"}, &out)
		var report training.Report
		if err != nil || json.Unmarshal([]byte(out.String()), &report) != nil || !report.Complete || report.New != 2-2*i || report.Unchanged != 2*i {
			t.Fatal("unexpected sync report", err)
		}
	}
}
