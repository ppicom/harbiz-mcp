package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
)

type generator struct {
	Start time.Time
	IDs   map[string]string
}

func (g generator) clean(key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			field := x[k]
			switch k {
			case "calEvents", "_id", "type", "date", "title", "completed", "description", "exercisesData", "exercises", "block", "superSetData", "rounds", "name", "sets", "target", "rest", "notes", "instructions", "video", "image", "newImages", "id", "exerciseId", "resultData", "comments", "weight", "reps":
				out[k] = g.clean(k, field)
			}
		}
		return out
	case []any:
		items := make([]any, len(x))
		for i, item := range x {
			items[i] = g.clean(key, item)
		}
		return items
	case string:
		if x == "" {
			return ""
		}
		switch key {
		case "type":
			switch x {
			case "workout", "wearableActivity", "simple", "block", "superset":
				return x
			}
		case "id", "_id", "exerciseId":
			if g.IDs[x] == "" {
				g.IDs[x] = fmt.Sprintf("demo%d", len(g.IDs)+1)
			}
			return g.IDs[x]
		case "date":
			d, err := time.Parse(time.RFC3339, x)
			if err == nil {
				return time.Date(2025, 1, 6, 11, 0, 0, 0, time.UTC).AddDate(0, 0, int(d.Sub(g.Start.UTC()).Hours()/24)).Format(time.RFC3339)
			}
		case "video", "newImages", "image":
			return "https://example.org/" + key
		case "rest", "sets", "target", "reps", "weight":
			return "2"
		}
		return "Demo " + key
	case float64:
		return 2
	case bool:
		return false
	default:
		return nil
	}
}

func synthesise(dir string, start time.Time, n int) error {
	g := generator{time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC), map[string]string{}}
	dest := filepath.Join(dir, "candidates")
	if os.Mkdir(dest, 0700) != nil {
		return harbiz.ErrInvalid
	}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%03d.json", i)
		b, err := os.ReadFile(filepath.Join(dir, name))
		var v any
		if err != nil || json.Unmarshal(b, &v) != nil {
			return harbiz.ErrInvalid
		}
		data, err := json.MarshalIndent(g.clean("", v), "", "  ")
		if err != nil || os.WriteFile(filepath.Join(dest, name), data, 0600) != nil {
			return harbiz.ErrInvalid
		}
	}
	return nil
}
