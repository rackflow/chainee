package clients

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Messaging is the chat capability: rooms, invitations and bot accounts.
type Messaging struct {
	BaseURL string
	Token   string
	Server  string // server name, used to build and parse user ids
	http    *http.Client
}

// NewMessaging builds a client with the platform's own access token.
func NewMessaging(baseURL, token, server string) *Messaging {
	return &Messaging{BaseURL: strings.TrimRight(baseURL, "/"), Token: token,
		Server: server, http: &http.Client{}}
}

func (m *Messaging) call(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, m.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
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

// Harden makes an existing room match the policy. A room created before the
// policy existed keeps its old rules, so the state is asserted on every
// reconcile rather than only at creation: a room that is joinable, or readable
// by whoever joins, is a leak that a one-time setting cannot repair.
func (m *Messaging) Harden(roomID string) error {
	states := []struct {
		Type    string         `json:"type"`
		Content map[string]any `json:"content"`
	}{
		{"m.room.guest_access", map[string]any{"guest_access": "forbidden"}},
		{"m.room.history_visibility", map[string]any{"history_visibility": "joined"}},
		{"m.room.power_levels", map[string]any{
			"invite": 50, "kick": 50, "ban": 50, "redact": 50,
			"events_default": 0, "state_default": 50, "users_default": 0,
			"events": map[string]any{
				"m.room.encryption": 100, "m.room.power_levels": 100,
				"m.room.history_visibility": 100, "m.room.server_acl": 100,
				"m.room.tombstone": 150,
			},
		}},
	}
	for _, s := range states {
		path := "/_matrix/client/v3/rooms/" + url.PathEscape(roomID) + "/state/" + s.Type + "/"
		if err := m.call("PUT", path, s.Content, nil); err != nil {
			return fmt.Errorf("harden %s: %w", s.Type, err)
		}
	}
	return nil
}

// Room is a created room.
type Room struct {
	ID    string
	Alias string
}

// EnsureRoom creates a room with the given alias when it does not exist.
//
// A room is public to the server but not published in a directory: invited only.
func (m *Messaging) EnsureRoom(alias, name, topic string) (*Room, error) {
	if id, err := m.ResolveAlias(alias); err == nil && id != "" {
		return &Room{ID: id, Alias: m.alias(alias)}, nil
	}
	var out struct {
		RoomID string `json:"room_id"`
	}
	err := m.call("POST", "/_matrix/client/v3/createRoom", map[string]any{
		"name":             name,
		"topic":            topic,
		"preset":           "private_chat",
		"room_alias_name":  alias,
		"visibility":       "private",
		"guest_access":     "forbidden",
		"initial_state": []map[string]any{
			{
				"type":      "m.room.history_visibility",
				"state_key": "",
				// a new joiner must not read what was said before they arrived.
				// "shared" hands the whole history to anyone who ever gets in.
				"content": map[string]any{"history_visibility": "joined"},
			},
			{
				"type":      "m.room.guest_access",
				"state_key": "",
				"content":   map[string]any{"guest_access": "forbidden"},
			},
			{
				"type":      "m.room.power_levels",
				"state_key": "",
				// only the platform invites. At 0, every member can pull anyone in,
				// including a federated stranger, and the room's contents go with it.
				"content": map[string]any{
					"invite": 50, "kick": 50, "ban": 50, "redact": 50,
					"events_default": 0, "state_default": 50, "users_default": 0,
					"events": map[string]any{
						"m.room.encryption": 100, "m.room.power_levels": 100,
						"m.room.history_visibility": 100, "m.room.server_acl": 100,
						"m.room.tombstone": 150,
					},
				},
			},
		},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &Room{ID: out.RoomID, Alias: m.alias(alias)}, nil
}

// ResolveAlias maps an alias to a room id, or "" when the alias is unknown.
func (m *Messaging) ResolveAlias(alias string) (string, error) {
	var out struct {
		RoomID string `json:"room_id"`
	}
	err := m.call("GET", "/_matrix/client/v3/directory/room/"+url.PathEscape(m.alias(alias)), nil, &out)
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			return "", nil
		}
		return "", err
	}
	return out.RoomID, nil
}

// Invite adds a user to a room. Inviting an existing member is not an error.
func (m *Messaging) Invite(roomID, userID string) error {
	err := m.call("POST", "/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+"/invite",
		map[string]any{"user_id": userID}, nil)
	if err != nil && strings.Contains(err.Error(), "already in the room") {
		return nil
	}
	return err
}

// Join makes the platform's own user a member, so it can post and observe.
// JoinAs adds another account to a room, using that account's own token. An
// invite is not a membership: an invited bot receives no message and can send
// none until it joins, so the platform must join it on its behalf.
func (m *Messaging) JoinAs(roomID, token string) error {
	req, err := http.NewRequest("POST", m.BaseURL+"/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+"/join", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("join %s: %d %s", roomID, resp.StatusCode, truncate(payload, 160))
	}
	return nil
}

// Leave removes an account from a room, using that account's own token. A bot
// added to a room it no longer belongs in stays reachable there forever; the
// platform's decision about where an agent listens has to be reversible.
func (m *Messaging) Leave(roomID, token string) error {
	req, err := http.NewRequest("POST", m.BaseURL+"/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+"/leave", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("leave %s: %d %s", roomID, resp.StatusCode, truncate(payload, 160))
	}
	return nil
}

func (m *Messaging) Join(roomID string) error {
	return m.call("POST", "/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+"/join", map[string]any{}, nil)
}

// SendMessage posts a text message to a room.
func (m *Messaging) SendMessage(roomID, text string) error {
	txn := fmt.Sprintf("chaine%d", len(text)+len(roomID))
	return m.call("PUT", "/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+
		"/send/m.room.message/"+txn, map[string]any{"msgtype": "m.text", "body": text}, nil)
}

// Members lists the joined members of a room.
func (m *Messaging) Members(roomID string) ([]string, error) {
	var out struct {
		Joined map[string]any `json:"joined"`
	}
	if err := m.call("GET", "/_matrix/client/v3/rooms/"+url.PathEscape(roomID)+"/members", nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Joined))
	for id := range out.Joined {
		ids = append(ids, id)
	}
	return ids, nil
}

// Whoami reports the account a token belongs to. A token outlives nothing: it
// dies with the homeserver that issued it, so a stored one must be checked
// before it is trusted.
func (m *Messaging) Whoami(token string) (string, error) {
	req, err := http.NewRequest("GET", m.BaseURL+"/_matrix/client/v3/account/whoami", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("token rejected: %d %s", resp.StatusCode, truncate(payload, 120))
	}
	var out struct {
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return "", err
	}
	return out.UserID, nil
}

// UserID builds a full user id from a local part.
func (m *Messaging) UserID(localpart string) string {
	return "@" + localpart + ":" + m.Server
}

// alias normalises a room alias to the full form.
func (m *Messaging) alias(name string) string {
	if strings.HasPrefix(name, "#") {
		return name
	}
	if i := strings.Index(name, ":"); i >= 0 {
		return "#" + name
	}
	return "#" + name + ":" + m.Server
}

// RegisterBot creates a non-interactive account and returns its access token.
// It is idempotent: an existing account is logged in instead of created.
func (m *Messaging) RegisterBot(localpart string) (string, error) {
	userID := m.UserID(localpart)
	password := "bot-" + localpart + "-" + m.Server
	var out struct {
		AccessToken string `json:"access_token"`
	}
	// the platform is an admin of its own homeserver, so accounts are created
	// through the admin API: registration is closed to the public
	path := "/_synapse/admin/v2/users/" + url.PathEscape(userID)
	err := m.call("PUT", path, map[string]any{
		"password": password, "admin": false, "deactivated": false,
		"displayname": localpart, "threepids": []any{},
	}, nil)
	// a 400 means the account already exists, which is why this is idempotent;
	// any other status is a real failure and must not be swallowed
	if err != nil && !strings.Contains(err.Error(), " 400 ") {
		return "", fmt.Errorf("create %s: %w", userID, err)
	}
	err = m.call("POST", "/_matrix/client/v3/login", map[string]any{
		"type":       "m.login.password",
		"identifier": map[string]any{"type": "m.id.user", "user": userID},
		"password":   password,
	}, &out)
	if err != nil {
		return "", err
	}
	return out.AccessToken, nil
}
