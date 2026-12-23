package harbiz

import (
	"net/http"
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
