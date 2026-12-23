package harbiz

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ppicom/harbiz-mcp/internal/private"
)

func digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func (c *Client) ArchiveKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == "" || c.restoreKey() != c.key {
		return ""
	}
	return c.key
}

func (c *Client) restoreKey() string {
	if c.Dir == "" {
		return ""
	}
	if _, err := os.Lstat(c.rejectionPath()); !errors.Is(err, os.ErrNotExist) {
		return ""
	}
	path := filepath.Join(c.Dir, "binding-"+digest(c.token))
	if private.Directory(c.Dir) != nil || private.File(path) != nil {
		return ""
	}
	data, err := os.ReadFile(path)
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
	if c.Dir == "" {
		return nil
	}
	if c.restoreKey() != key {
		c.key = ""
		if err := os.Remove(c.rejectionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if writePrivate(c.Dir, "binding-"+digest(c.token), []byte(key)) != nil {
			return nil
		}
	}
	c.key = key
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

func (c *Client) rejectionPath() string {
	return filepath.Join(c.Dir, "binding-rejected-"+digest(c.token))
}

func (c *Client) revoke(remove func(string) error) error {
	defer func() { c.token, c.key, c.pending = "", "", false }()
	if c.Dir == "" {
		return nil
	}
	path := filepath.Join(c.Dir, "binding-"+digest(c.token))
	markerErr := writePrivate(c.Dir, filepath.Base(c.rejectionPath()), nil)
	err := remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) || markerErr == nil {
		return nil
	}
	if writePrivate(c.Dir, filepath.Base(path), nil) == nil {
		return nil
	}
	return fmt.Errorf("%w. Cannot revoke local archive access. Check configuration directory permissions", ErrAuth)
}
