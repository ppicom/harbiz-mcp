package harbiz

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var bindingKey = regexp.MustCompile("^[a-f0-9]{64}$")

func digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func (c *Client) ArchiveKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.key
}

func (c *Client) restoreKey() string {
	if c.Dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(c.Dir, "binding-"+digest(c.token)))
	if err != nil || len(data) != 64 || !bindingKey.Match(data) {
		return ""
	}
	return string(data)
}

func (c *Client) bindVerifiedToken() error {
	if c.key != "" {
		return nil
	}
	key := digest(c.token)
	if id := clientID(c.token); id != "" {
		key = digest("client:" + id)
	}
	if c.account != "" && c.account != key {
		return ErrAuth
	}
	c.account = key
	if c.Dir != "" && writePrivate(c.Dir, "binding-"+digest(c.token), []byte(key)) == nil {
		c.key = key
	}
	return nil
}

func clientID(token string) string {
	var claims struct{ ClientID string }
	parts := strings.Split(token, ".")
	if len(parts) == 3 {
		raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
		if json.Unmarshal(raw, &claims) == nil && claims.ClientID != "" {
			return claims.ClientID
		}
	}
	return ""
}
