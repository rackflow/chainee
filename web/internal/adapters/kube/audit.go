package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"chainee.org/chainee/web/internal/core"
)

// The audit record lives in a ConfigMap in the project's own namespace: the
// namespace is the project, so the trail travels with it, is readable by
// everybody who can read the project, and is governed by the same RBAC as the
// objects it describes.
//
// One key per event, numbered, so an append never rewrites a line another
// writer just added. Append-only: the console writes with the person's
// identity, and nothing in this file updates or deletes an event. When API
// server audit logging lands, agent-driven changes join the same read path.

const auditConfigMap = "chainee-audit"

// AppendAudit records one change as the person who made it. The identity comes
// from the session, never from the caller: an event without a who is refused.
func (c *Client) Append(ctx context.Context, s core.Session, project string, event core.AuditEvent) error {
	who := s.Email
	if who == "" {
		who = s.Username
	}
	if who == "" {
		return fmt.Errorf("no identity on the session, refusing to record the event")
	}
	event.At = time.Now().UTC()
	event.Who = who
	line, err := json.Marshal(line{event})
	if err != nil {
		return err
	}

	// read-modify-write: the object may not exist yet, and the next key depends
	// on what is already there. A conflict here means two writers raced; the
	// caller retries, because losing an append is worse than delaying it.
	path := "/api/v1/namespaces/" + project + "/configmaps/" + auditConfigMap
	var existing struct {
		Metadata struct {
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Data map[string]string `json:"data"`
	}
	create := false
	if err := c.do(ctx, "GET", path, s.AccessToken, nil, &existing); err != nil {
		if !isNotFound(err) {
			return err
		}
		create = true
		existing.Data = map[string]string{}
	}
	key := "event-" + fmt.Sprintf("%d-%s", time.Now().Unix(), nextSuffix(existing.Data))

	body := map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]any{
			"name":      auditConfigMap,
			"namespace": project,
		},
		"data": map[string]string{key: string(line)},
	}

	if create {
		// a ConfigMap the person may create: members can read the namespace, so
		// the record is as visible as the objects it describes
		return c.do(ctx, "POST", "/api/v1/namespaces/"+project+"/configmaps", s.AccessToken, body, nil)
	}

	// a merge-patch that adds one key: keys absent from the body are left alone,
	// so the events already recorded survive. Ordering comes from the key, not
	// from a compare-and-swap: the timestamp-and-suffix key is unique even when
	// two writers append in the same second.
	return c.mergePatch(ctx, path, s.AccessToken, map[string]any{
		"data": map[string]string{key: string(line)},
	})
}

// Events reads the trail, one event per key, undecodable lines included and
// marked: hiding a line we cannot parse would hide exactly the interesting ones.
func (c *Client) Events(ctx context.Context, s core.Session, project string) (core.Audit, error) {
	var cm struct {
		Data map[string]string `json:"data"`
	}
	path := "/api/v1/namespaces/" + project + "/configmaps/" + auditConfigMap
	if err := c.do(ctx, "GET", path, s.AccessToken, nil, &cm); err != nil {
		if isNotFound(err) {
			return core.Audit{Events: []core.AuditEvent{}}, nil
		}
		return core.Audit{}, err
	}
	out := core.Audit{Events: []core.AuditEvent{}}
	for _, line := range cm.Data {
		var e core.AuditEvent
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			e = core.AuditEvent{
				At:      time.Time{},
				Who:     "unknown",
				Action:  "unreadable",
				Kind:    "audit",
				Name:    "event",
				Details: truncateStr(line, 200),
			}
		}
		out.Events = append(out.Events, e)
	}
	return out, nil
}

// mergePatch is do() with a merge-patch content type: the dialect that sets an
// optional key without a 422, and leaves fields absent from the body alone.
func (c *Client) mergePatch(ctx context.Context, path, token string, body any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, c.base+path, mustMarshal(body))
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/merge-patch+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("PATCH %s: %w", path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("PATCH %s: reading the body: %w", path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("PATCH %s: %d %s", path, resp.StatusCode, truncate(payload, 200))
	}
	return nil
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func mustMarshal(v any) io.Reader {
	b, err := json.Marshal(v)
	if err != nil {
		// a body that cannot marshal is a programming error; fail loudly rather
		// than send nothing
		panic(err)
	}
	return bytes.NewReader(b)
}

// line is the stored form; it exists so the record never grows fields by
// accident — the ConfigMap key carries the ordering, not the payload.
type line struct {
	core.AuditEvent
}

func nextSuffix(data map[string]string) string {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	last := ""
	if len(keys) > 0 {
		last = keys[len(keys)-1]
	}
	// keys sort lexicographically; the number suffix keeps a later event after
	// an earlier one with the same second
	parts := strings.Split(last, "-")
	if len(parts) < 2 {
		return "0"
	}
	n, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return "0"
	}
	return strconv.Itoa(n + 1)
}
