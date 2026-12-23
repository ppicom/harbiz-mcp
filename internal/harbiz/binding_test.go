package harbiz

import (
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type expired struct{ calls int }

func (r *expired) RoundTrip(req *http.Request) (*http.Response, error) {
	r.calls++
	return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("sensitive")), Header: http.Header{}}, nil
}

func TestRejectedSessionLosesBinding(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	t.Setenv("HARBIZ_TOKEN_FILE", "")
	if err := saveSession(dir, "test-only"); err != nil {
		t.Fatal(err)
	}
	c := Client{Dir: dir, Transport: replay{"GET /api" + week: `{"calEvents":[]}`}}
	if err := c.get(t.Context(), week, new(any)); err != nil || c.ArchiveKey() == "" {
		t.Fatal("missing initial binding", err)
	}
	r := &expired{}
	c.Transport = r
	if err := c.get(t.Context(), week, new(any)); err != ErrAuth || r.calls != 1 || c.ArchiveKey() != "" {
		t.Fatal("rejected session retained")
	}
	restarted := Client{Dir: dir, Transport: replay{}}
	if err := restarted.get(t.Context(), week, new(any)); err != ErrUnavailable || restarted.ArchiveKey() != "" {
		t.Fatal("rejected session unlocked archive after restart")
	}
}

func TestAccountChange(t *testing.T) {
	dir := t.TempDir()
	c := Client{Dir: dir, token: "one"}
	if c.restoreKey() != "" {
		t.Fatal("unverified binding")
	}
	if err := c.bindVerifiedToken(); err != nil {
		t.Fatal(err)
	}
	first := c.ArchiveKey()
	c.key, c.token = "", "two"
	if c.restoreKey() != "" || c.bindVerifiedToken() != ErrAuth {
		t.Fatal("account switched during session")
	}
	other := Client{Dir: dir, token: "two"}
	if err := other.bindVerifiedToken(); err != nil || other.ArchiveKey() == first {
		t.Fatal("mixed accounts")
	}
}

func TestMisplacedBinding(t *testing.T) {
	dir := t.TempDir()
	token := "demo." + base64.RawURLEncoding.EncodeToString([]byte(`{"clientId":"first"}`)) + ".test"
	c := Client{Dir: dir, token: token}
	other := digest("client:second")
	if err := writePrivate(dir, "binding-"+digest(token), []byte(other)); err != nil {
		t.Fatal(err)
	}
	if c.restoreKey() != "" {
		t.Fatal("restored a different account offline")
	}
	c.key = other
	if c.bindVerifiedToken() != ErrAuth {
		t.Fatal("trusted a different binding after a live read")
	}
	c.key = ""
	if c.bindVerifiedToken() != nil || c.restoreKey() != digest("client:first") {
		t.Fatal("did not repair misplaced binding")
	}
}

func TestFailedBindingRemoval(t *testing.T) {
	dir := t.TempDir()
	const token = "test-only"
	c := Client{Dir: dir, token: token}
	if err := c.bindVerifiedToken(); err != nil {
		t.Fatal(err)
	}
	other := Client{Dir: dir, token: token, key: c.ArchiveKey()}
	if other.ArchiveKey() == "" {
		t.Fatal("missing initial binding")
	}
	if err := c.revoke(func(string) error { return os.ErrPermission }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "binding-"+digest(token))); err != nil {
		t.Fatal("expected stale binding file")
	}
	restarted := Client{Dir: dir, token: token}
	if c.ArchiveKey() != "" || other.ArchiveKey() != "" || restarted.restoreKey() != "" {
		t.Fatal("rejected token still authorized")
	}
}
