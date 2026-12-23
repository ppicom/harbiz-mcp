package harbiz

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
	if err != nil || string(data) != archiveIdentity(c.token) {
		return ""
	}
	return string(data)
}

func archiveIdentity(token string) string {
	if id := clientID(token); id != "" {
		return digest("client:" + id)
	}
	return digest(token)
}

func (c *Client) bindVerifiedToken() error {
	key := archiveIdentity(c.token)
	if c.key != "" && c.key != key {
		return ErrAuth
	}
	if c.account != "" && c.account != key {
		return ErrAuth
	}
	c.account = key
	if c.key == "" && c.Dir != "" && writePrivate(c.Dir, "binding-"+digest(c.token), []byte(key)) == nil {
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
