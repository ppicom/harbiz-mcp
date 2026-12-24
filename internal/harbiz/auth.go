package harbiz

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ppicom/harbiz-mcp/internal/private"
)

const app = "com.dudyfit.appname"

var ErrSetup = errors.New("set both HARBIZ_EMAIL and HARBIZ_PASSWORD or supply a client token file through HARBIZ_TOKEN_FILE")

type Client struct {
	Transport    http.RoundTripper
	Dir          string
	mu           sync.Mutex
	key, account string
	token        string
	pending      bool
}

type credentials struct{ email, password, account string }
type sessionFile struct {
	Authorization string `json:"authorization"`
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.read(ctx, path, out, nil)
}

func (c *Client) read(ctx context.Context, path string, out any, validate func() bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cred := credentials{os.Getenv("HARBIZ_EMAIL"), os.Getenv("HARBIZ_PASSWORD"), os.Getenv("HARBIZ_CLIENT_ID")}
	if (cred.email == "") != (cred.password == "") {
		return ErrSetup
	}
	for attempt := 0; attempt < 2; attempt++ {
		if c.token == "" {
			token, err := c.authenticate(ctx, cred)
			if err != nil {
				return err
			}
			c.token = token
			c.pending = cred.email != ""
			c.key = c.restoreKey()
			if c.key != "" {
				if c.account != "" && c.account != c.key {
					c.key = ""
					c.token = ""
					return ErrAuth
				}
				c.account = c.key
			}
		}
		err := request(ctx, c.Transport, path, c.token, nil, out)
		if err == nil {
			if validate != nil && !validate() {
				return ErrInvalid
			}
			if err := c.bindVerifiedToken(); err != nil {
				c.token, c.key = "", ""
				return err
			}
			if c.pending {
				if saveSession(c.Dir, c.token) != nil {
					return errors.New("cannot save Harbiz client token")
				}
				c.pending = false
			}
			return nil
		}
		if err != ErrAuth {
			return err
		}
		if err := c.revoke(os.Remove); err != nil {
			return err
		}
		if cred.email == "" {
			break
		}
	}
	return ErrAuth
}

func (c *Client) authenticate(ctx context.Context, cred credentials) (string, error) {
	if cred.email == "" {
		path := os.Getenv("HARBIZ_TOKEN_FILE")
		if path == "" {
			path = filepath.Join(c.Dir, "session.json")
			if private.Directory(c.Dir) != nil || private.File(path) != nil {
				return "", ErrSetup
			}
		}
		return readToken(path)
	}
	var user, client struct{ Token string }
	login := map[string]string{"email": cred.email, "password": cred.password, "app": app}
	if err := request(ctx, c.Transport, "/user/login", "", login, &user); err != nil {
		return "", err
	}
	if user.Token == "" {
		return "", ErrAuth
	}
	var accounts []struct{ ClientID string }
	if err := request(ctx, c.Transport, "/user/accountsList?app="+app, user.Token, nil, &accounts); err != nil {
		return "", err
	}
	if len(accounts) == 1 && cred.account == "" {
		cred.account = accounts[0].ClientID
	}
	for _, a := range accounts {
		if a.ClientID == "" || a.ClientID != cred.account {
			continue
		}
		selection := map[string]string{"clientId": a.ClientID, "app": app}
		if err := request(ctx, c.Transport, "/user/loginClientProfessional", user.Token, selection, &client); err != nil {
			return "", err
		}
		if client.Token == "" {
			return "", ErrAuth
		}
		if id := clientID(client.Token); id != "" && id != a.ClientID {
			return "", ErrAuth
		}
		return client.Token, nil
	}
	return "", errors.New("set HARBIZ_CLIENT_ID to one of your Harbiz accounts")
}

func readToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	var session sessionFile
	if err != nil || json.Unmarshal(data, &session) != nil {
		return "", ErrSetup
	}
	token, ok := strings.CutPrefix(session.Authorization, "Bearer ")
	if !ok || token == "" || strings.ContainsAny(token, " \r\n\t") {
		return "", ErrSetup
	}
	return token, nil
}

func saveSession(dir, token string) error {
	data, err := json.Marshal(sessionFile{"Bearer " + token})
	if err != nil {
		return err
	}
	return writePrivate(dir, "session.json", data)
}

func writePrivate(dir, name string, data []byte) error {
	if err := private.Directory(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".harbiz-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
