package harbiz

import "testing"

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
