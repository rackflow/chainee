// Package clients talks to the bricks. No controller speaks HTTP directly.
package clients

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Identity is the user directory capability.
type Identity struct {
	BaseURL string
	Token   string
	http    *http.Client
}

// NewIdentity builds a directory client.
func NewIdentity(baseURL, token string) *Identity {
	return &Identity{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, http: &http.Client{}}
}

func (i *Identity) call(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, i.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+i.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := i.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, truncate(payload, 200))
	}
	if out != nil && len(payload) > 0 {
		return json.Unmarshal(payload, out)
	}
	return nil
}

// Group returns a group id by name, or empty when absent.
func (i *Identity) Group(name string) (string, error) {
	var res struct {
		Results []struct {
			PK json.RawMessage `json:"pk"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/core/groups/?name="+url.QueryEscape(name), nil, &res); err != nil {
		return "", err
	}
	if len(res.Results) == 0 {
		return "", nil
	}
	return pkString(res.Results[0].PK), nil
}

// EnsureGroup creates the group when missing.
func (i *Identity) EnsureGroup(name string) (string, error) {
	if pk, err := i.Group(name); err != nil || pk != "" {
		return pk, err
	}
	var out struct {
		PK json.RawMessage `json:"pk"`
	}
	err := i.call("POST", "/api/v3/core/groups/", map[string]any{"name": name}, &out)
	return pkString(out.PK), err
}

// User returns a user id by email.
func (i *Identity) User(handle string) (string, error) {
	var res struct {
		Results []struct {
			PK json.RawMessage `json:"pk"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/core/users/?email="+url.QueryEscape(handle), nil, &res); err != nil {
		return "", err
	}
	if len(res.Results) == 0 {
		return "", nil
	}
	return pkString(res.Results[0].PK), nil
}

// EnsureUser creates the user in the group when missing, returning its id and a
// generated password when the user was created.
func (i *Identity) EnsureUser(handle, groupPK string) (string, string, error) {
	if pk, err := i.User(handle); err != nil || pk != "" {
		return pk, "", err
	}
	var out struct {
		PK json.RawMessage `json:"pk"`
	}
	username := UsernameFor(handle, func(name string) (string, bool) {
		res := struct {
			Results []struct {
				Email string `json:"email"`
			} `json:"results"`
		}{}
		if err := i.call("GET", "/api/v3/core/users/?username="+url.QueryEscape(name), nil, &res); err != nil {
			return "", false
		}
		if len(res.Results) == 0 {
			return "", false
		}
		return res.Results[0].Email, true
	})
	body := map[string]any{
		"username":  username,
		"name":      username,
		"email":     handle,
		"type":      "internal",
		"is_active": true,
	}
	// groups are optional: membership is the platform's business, and an agent
	// account belongs to no directory group
	if groupPK != "" {
		body["groups"] = []string{groupPK}
	}
	err := i.call("POST", "/api/v3/core/users/", body, &out)
	if err != nil {
		return "", "", err
	}
	pw := randomPassword()
	pk := pkString(out.PK)
	if err := i.call("POST", "/api/v3/core/users/"+pk+"/set_password/",
		map[string]any{"password": pw}, nil); err != nil {
		return pk, "", err
	}
	return pk, pw, nil
}

// pkString normalises an id that the directory may return as a uuid string or
// as a number.
func pkString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	return strings.Trim(s, "\"")
}

// InGroup reports whether a user belongs to a group. The detail endpoint
// carries the membership list; the list endpoint does not.
func (i *Identity) InGroup(userPK, groupPK string) (bool, error) {
	var user struct {
		Groups []json.RawMessage `json:"groups"`
	}
	if err := i.call("GET", "/api/v3/core/users/"+url.PathEscape(userPK)+"/", nil, &user); err != nil {
		return false, err
	}
	for _, g := range user.Groups {
		if pkString(g) == groupPK {
			return true, nil
		}
	}
	return false, nil
}

// SetPassword forces the password for an existing user, so the stored password
// always works.
func (i *Identity) SetPassword(pk, password string) error {
	return i.call("POST", "/api/v3/core/users/"+pk+"/set_password/",
		map[string]any{"password": password}, nil)
}

func randomPassword() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}

// UsernameFor picks a server-unique username for a handle. The local part is
// preferred; if it is already taken by a different address, the domain is
// appended, because two people can share a local part across domains.
func UsernameFor(handle string, taken func(string) (string, bool)) string {
	base := strings.Split(handle, "@")[0]
	if email, exists := taken(base); !exists || email == handle {
		return base
	}
	domain := handle[strings.Index(handle, "@")+1:]
	suffix := sha256.Sum256([]byte(domain))
	return base + "-" + hex.EncodeToString(suffix[:])[:6]
}
