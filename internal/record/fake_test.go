package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSynthetic(t *testing.T) {
	g := generator{time.Now(), map[string]string{}}
	raw := map[string]any{"notes": "private", "id": "private", "exerciseId": "private", "token": "private", "video": "private", "target": nil}
	b, _ := json.Marshal(g.clean("", raw))
	if strings.Contains(string(b), "private") || strings.Count(string(b), "demo1") != 2 || strings.Contains(string(b), "token") {
		t.Fatal("unsafe synthetic output")
	}
}

func TestStableIDs(t *testing.T) {
	raw := map[string]any{"id": "second", "_id": "first", "exerciseId": "second"}
	for range 20 {
		g := generator{IDs: map[string]string{}}
		out := g.clean("", raw).(map[string]any)
		if out["_id"] != "demo1" || out["id"] != "demo2" || out["exerciseId"] != "demo2" {
			t.Fatal("unstable synthetic IDs")
		}
	}
}
