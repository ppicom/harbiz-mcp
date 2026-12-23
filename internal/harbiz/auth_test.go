package harbiz

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCredentials(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HARBIZ_TOKEN_FILE", "")
	t.Setenv("HARBIZ_CLIENT_ID", "")
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	r := replay{
		"POST /api/user/login":                   `{"token":"user"}`,
		"GET /api/user/accountsList?app=" + app:  `[{"clientId":"demo"}]`,
		"POST /api/user/loginClientProfessional": `{"token":"client"}`,
		"GET /api" + week:                        `{"calEvents":[]}`,
	}
	get := func() error { c := Client{Dir: dir, Transport: r}; return c.get(t.Context(), week, new(any)) }
	if get() != ErrSetup {
		t.Fatal("missing token")
	}
	t.Setenv("HARBIZ_EMAIL", "demo@example.org")
	if get() != ErrSetup {
		t.Fatal("partial pair")
	}
	t.Setenv("HARBIZ_PASSWORD", "dummy")
	if err := get(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	delete(r, "POST /api/user/login")
	if err := get(); err != nil {
		t.Fatal(err)
	}
}

type retryLogin struct {
	replay
	logins, reads int
}

func (r *retryLogin) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.URL.Path {
	case "/api/user/login":
		r.logins++
	case "/api/agenda/eventsByPeriodV2/":
		r.reads++
		if r.reads == 1 {
			return new(expired).RoundTrip(req)
		}
		if req.Header.Get("Authorization") != "Bearer client" {
			return nil, ErrAuth
		}
	}
	return r.replay.RoundTrip(req)
}

func TestAccountSelectionAndRetry(t *testing.T) {
	t.Setenv("HARBIZ_EMAIL", "demo@example.org")
	t.Setenv("HARBIZ_PASSWORD", "dummy")
	t.Setenv("HARBIZ_CLIENT_ID", "")
	r := &retryLogin{replay: replay{
		"POST /api/user/login":                   `{"token":"user"}`,
		"GET /api/user/accountsList?app=" + app:  `[{"clientId":"first"},{"clientId":"second"}]`,
		"POST /api/user/loginClientProfessional": `{"token":"client"}`,
		"GET /api" + week:                        `{"calEvents":[]}`,
	}}
	c := Client{Dir: t.TempDir(), Transport: r}
	if err := c.get(t.Context(), week, new(any)); err == nil || r.reads != 0 {
		t.Fatal("selected an arbitrary account")
	}
	t.Setenv("HARBIZ_CLIENT_ID", "second")
	r.logins = 0
	if err := c.get(t.Context(), week, new(any)); err != nil || r.logins != 2 || r.reads != 2 {
		t.Fatal("expected one login retry", err)
	}
}

func TestReplaceSessionOnlyAfterVerifiedRead(t *testing.T) {
	t.Setenv("HARBIZ_EMAIL", "demo@example.org")
	t.Setenv("HARBIZ_PASSWORD", "dummy")
	t.Setenv("HARBIZ_CLIENT_ID", "")
	dir := t.TempDir()
	if err := saveSession(dir, "previous"); err != nil {
		t.Fatal(err)
	}
	r := replay{
		"POST /api/user/login":                   `{"token":"user"}`,
		"GET /api/user/accountsList?app=" + app:  `[{"clientId":"demo"}]`,
		"POST /api/user/loginClientProfessional": `{"token":"next"}`,
	}
	check := func(c *Client, want error, stored string) {
		t.Helper()
		if _, err := c.Schedule(t.Context(), "2025-01-06", "2025-01-12"); err != want {
			t.Fatal(err)
		}
		if got, err := readToken(filepath.Join(dir, "session.json")); err != nil || got != stored {
			t.Fatal("unexpected session replacement")
		}
	}
	c := &Client{Dir: dir, Transport: r}
	check(c, ErrUnavailable, "previous")
	r["GET /api"+week] = "{}"
	check(c, ErrInvalid, "previous")
	r["GET /api"+week] = `{"calEvents":[]}`
	check(&Client{Dir: dir, Transport: r, account: digest("previous")}, ErrAuth, "previous")
	check(c, nil, "next")
}

func TestRestoredConfigPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes")
	}
	dir := t.TempDir()
	t.Setenv("HARBIZ_TOKEN_FILE", "")
	t.Setenv("HARBIZ_EMAIL", "")
	t.Setenv("HARBIZ_PASSWORD", "")
	path := filepath.Join(dir, "session.json")
	if saveSession(dir, "test") != nil || os.Chmod(dir, 0755) != nil || os.Chmod(path, 0644) != nil {
		t.Fatal("setup failed")
	}
	c := Client{Dir: dir, Transport: replay{"GET /api" + week: `{"calEvents":[]}`}}
	if err := c.get(t.Context(), week, new(any)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{dir: 0700, path: 0600} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Fatal("unsafe config permissions")
		}
	}
}
