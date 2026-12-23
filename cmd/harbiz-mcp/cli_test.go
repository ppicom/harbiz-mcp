package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	for _, test := range []struct {
		args   []string
		output string
	}{
		{[]string{"version"}, version},
		{[]string{"--help"}, usage},
	} {
		var out bytes.Buffer
		if err := run(t.Context(), test.args, &out); err != nil || strings.TrimSpace(out.String()) != test.output {
			t.Fatal(test.args, err)
		}
	}
}
func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"login"}, {"sync", "--from", "2025-01-01"}, {"sync", "--bad", "private"}} {
		var out bytes.Buffer
		if err := run(t.Context(), args, &out); err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
			t.Fatal("expected a safe error")
		}
	}
}
