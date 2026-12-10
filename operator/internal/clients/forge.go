package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Forge is the git forge capability.
type Forge struct {
	BaseURL string
	User    string
	Pass    string
	http    *http.Client
}

// NewForge builds a forge client with admin credentials.
func NewForge(baseURL, user, pass string) *Forge {
	return &Forge{BaseURL: strings.TrimRight(baseURL, "/"), User: user, Pass: pass, http: &http.Client{}}
}

func (f *Forge) call(method, path string, body any, out any) (int, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, f.BaseURL+path, rdr)
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(f.User, f.Pass)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusUnprocessableEntity {
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, truncate(payload, 200))
	}
	if out != nil && len(payload) > 0 {
		_ = json.Unmarshal(payload, out)
	}
	return resp.StatusCode, nil
}

// EnsureOrg creates the organisation when missing.
func (f *Forge) EnsureOrg(name string) error {
	code, _ := f.call("GET", "/api/v1/orgs/"+url.PathEscape(name), nil, nil)
	if code == 200 {
		return nil
	}
	_, err := f.call("POST", "/api/v1/orgs", map[string]any{"username": name, "visibility": "private"}, nil)
	return err
}

type team struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// EnsureTeam returns the team id, creating it when missing.
func (f *Forge) EnsureTeam(org, name, permission string) (int64, error) {
	var teams []team
	if _, err := f.call("GET", "/api/v1/orgs/"+url.PathEscape(org)+"/teams", nil, &teams); err != nil {
		return 0, err
	}
	for _, t := range teams {
		if t.Name == name {
			return t.ID, nil
		}
	}
	var created team
	_, err := f.call("POST", "/api/v1/orgs/"+url.PathEscape(org)+"/teams", map[string]any{
		"name": name, "permission": permission,
		"units": []string{"repo.code", "repo.issues", "repo.pulls", "repo.releases", "repo.wiki"},
	}, &created)
	return created.ID, err
}

// EnsureUser creates a forge account when missing.
// EnsureUser creates a forge account. It returns the login it settled on, which
// may differ from the local part of the email when that name is already taken by
// a different address.
func (f *Forge) EnsureUser(username, email, password string) (string, error) {
	username = UsernameFor(email, func(name string) (string, bool) {
		u := struct {
			Email string `json:"email"`
		}{}
		code, err := f.call("GET", "/api/v1/users/"+url.PathEscape(name), nil, &u)
		if err != nil || code != 200 {
			return "", false
		}
		return u.Email, true
	})
	if code, _ := f.call("GET", "/api/v1/users/"+url.PathEscape(username), nil, nil); code == 200 {
		return username, nil
	}
	_, err := f.call("POST", "/api/v1/admin/users", map[string]any{
		"username": username, "email": email, "password": password,
		"must_change_password": false, "visibility": "private",
	}, nil)
	return username, err
}

// UserExists reports whether a forge account exists.
func (f *Forge) UserExists(username string) (bool, error) {
	u := struct {
		Login string `json:"login"`
	}{}
	code, err := f.call("GET", "/api/v1/users/"+url.PathEscape(username), nil, &u)
	if err != nil {
		// an unknown login is an answer, not a failure: the account appears on
		// first single-sign-on login
		if strings.Contains(err.Error(), "404") {
			return false, nil
		}
		return false, err
	}
	return code == 200 && u.Login != "", nil
}

// SetPassword forces the password of an existing account.
func (f *Forge) SetPassword(username, password string) error {
	code, err := f.call("PATCH", "/api/v1/admin/users/"+url.PathEscape(username), map[string]any{
		"source_id": 0, "login_name": username, "password": password,
		"must_change_password": false, "active": true,
	}, nil)
	if err != nil {
		return err
	}
	if code >= 300 {
		return fmt.Errorf("set password %s: status %d", username, code)
	}
	return nil
}

// AddTeamMember adds a user to a team.
func (f *Forge) AddTeamMember(teamID int64, username string) error {
	_, err := f.call("PUT", fmt.Sprintf("/api/v1/teams/%d/members/%s", teamID, url.PathEscape(username)), nil, nil)
	return err
}

// EnsureRepo creates the repository in the org when missing. With a source URL
// the repository is imported (history included), otherwise it starts empty.
func (f *Forge) EnsureRepo(org, name, cloneURL string) error {
	// a 404 here is the expected answer for a repository that does not exist
	// yet: it must not be mistaken for a failure, or import never runs
	code, err := f.call("GET", "/api/v1/repos/"+url.PathEscape(org)+"/"+url.PathEscape(name), nil, nil)
	if err == nil && code == 200 {
		return nil
	}
	if cloneURL != "" {
		// git needs a username to authenticate, and url.UserPassword keeps the
		// credential out of the JSON body a log might print
		if u, uerr := url.Parse(cloneURL); uerr == nil && u.User != nil {
			user := u.User.Username()
			pass, _ := u.User.Password()
			u.User = nil
			_, err := f.call("POST", "/api/v1/repos/migrate", map[string]any{
				"clone_addr": u.String(), "auth_username": user, "auth_password": pass,
				"repo_name": name, "repo_owner": org,
				"service": "git", "mirror": false, "private": true,
			}, nil)
			return err
		}
		_, err := f.call("POST", "/api/v1/repos/migrate", map[string]any{
			"clone_addr": cloneURL, "repo_name": name, "repo_owner": org,
			"service": "git", "mirror": false, "private": true,
		}, nil)
		return err
	}
	_, err = f.call("POST", "/api/v1/orgs/"+url.PathEscape(org)+"/repos",
		map[string]any{"name": name, "private": true, "auto_init": true}, nil)
	return err
}

// Repo returns the repository's full name and default branch.
func (f *Forge) Repo(org, name string) (fullName, branch string, err error) {
	var out struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	}
	code, err := f.call("GET", "/api/v1/repos/"+url.PathEscape(org)+"/"+url.PathEscape(name), nil, &out)
	if err != nil {
		return "", "", err
	}
	if code != 200 {
		return "", "", fmt.Errorf("repo %s/%s not found", org, name)
	}
	return out.FullName, out.DefaultBranch, nil
}

// GrantTeamRepo gives a team access to a repository.
func (f *Forge) GrantTeamRepo(teamID int64, org, repo, permission string) error {
	_, err := f.call("PUT", fmt.Sprintf("/api/v1/teams/%d/repos/%s/%s", teamID,
		url.PathEscape(org), url.PathEscape(repo)), map[string]any{"permission": permission}, nil)
	return err
}

// OrgRepos lists repository names in an organisation.
func (f *Forge) OrgRepos(org string) ([]string, error) {
	var repos []struct {
		Name string `json:"name"`
	}
	if _, err := f.call("GET", "/api/v1/orgs/"+url.PathEscape(org)+"/repos", nil, &repos); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(repos))
	for _, r := range repos {
		out = append(out, r.Name)
	}
	return out, nil
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// EnsureSSHKey registers a public key for a user, replacing a stale key that
// carries the same title.
func (f *Forge) EnsureSSHKey(username, title, publicKey string) error {
	// every key this platform adds starts with one of these prefixes; a rename
	// must not leave the old one behind, which is why the previous product name
	// is still listed
	return f.ensureKey(username, title, publicKey, []string{"chainee-", "chaine-"})
}
func (f *Forge) ensureKey(username, title, publicKey string, prefixes []string) error {
	var keys []struct {
		ID    int64  `json:"id"`
		Key   string `json:"key"`
		Title string `json:"title"`
	}
	if _, err := f.call("GET", "/api/v1/users/"+url.PathEscape(username)+"/keys", nil, &keys); err != nil {
		return err
	}
	body := strings.Fields(publicKey)
	if len(body) < 2 {
		return fmt.Errorf("malformed public key")
	}
	// remove every key this platform owns for this user before deciding whether
	// anything is left to add: a stale key must not keep access, and a key from
	// before a rename must not be mistaken for the current one
	alreadyRegistered := false
	for _, k := range keys {
		parts := strings.Fields(k.Key)
		if len(parts) >= 2 && parts[1] == body[1] && k.Title == title {
			alreadyRegistered = true
			continue
		}
		if !hasAnyPrefix(k.Title, prefixes) {
			continue
		}
		_, _ = f.call("DELETE", fmt.Sprintf("/api/v1/admin/users/%s/keys/%d", url.PathEscape(username), k.ID), nil, nil)
	}
	if alreadyRegistered {
		return nil
	}
	code, err := f.call("POST", "/api/v1/admin/users/"+url.PathEscape(username)+"/keys",
		map[string]any{"title": title, "key": publicKey}, nil)
	if err != nil {
		return err
	}
	if code != 201 {
		return fmt.Errorf("add key %s: status %d", username, code)
	}
	return nil
}

// Users maps forge logins to their email, for collision checks.
func (f *Forge) Users(ctx context.Context) (map[string]string, error) {
	users := []struct {
		Login string `json:"login"`
		Email string `json:"email"`
	}{}
	if _, err := f.call("GET", "/api/v1/admin/users", nil, &users); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(users))
	for _, u := range users {
		out[u.Login] = u.Email
	}
	return out, nil
}
