package kube

import (
	"context"
	"os"
	"testing"

	"chainee.org/chainee/web/internal/core"
)

// TestGetAgainstTheCluster reads a real namespace. Skipped unless pointed at a
// cluster, because the adapters are otherwise tested against recorded responses and
// a recorded response cannot be wrong about a field name the way a cluster can.
//
//	go test ./web/internal/adapters/kube -run Live -v
func TestGetAgainstTheCluster(t *testing.T) {
	server, token := os.Getenv("CHAINEE_API"), os.Getenv("CHAINEE_TOKEN")
	if server == "" || token == "" {
		t.Skip("set CHAINEE_API and CHAINEE_TOKEN to read a real namespace")
	}
	c := New(server, "", nil)
	detail, err := c.Get(context.Background(), core.Session{AccessToken: token}, os.Getenv("CHAINEE_PROJECT"))
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	t.Logf("project %q team=%q phase=%q", detail.Project.Name, detail.Project.Team, detail.Project.Phase)
	t.Logf("  members %d, repositories %d, agents %d, rooms %d, capabilities %d",
		len(detail.Members), len(detail.Repositories), len(detail.Agents), len(detail.Rooms), len(detail.Capabilities))
	for _, m := range detail.Members {
		t.Logf("  member   %-14s %-30s %-11s %s", m.Name, m.Handle, m.Role, m.Phase)
	}
	for _, a := range detail.Agents {
		t.Logf("  agent    %-14s %-16s %-10s %s", a.Name, a.Template, a.Phase, a.Revision)
	}
	for _, r := range detail.Repositories {
		t.Logf("  repo     %-14s %-11s %-28s %s", r.Name, r.Mode, r.FullName, r.Phase)
	}
	for _, r := range detail.Rooms {
		t.Logf("  room     %-20s %-32s %d invited", r.Name, r.Alias, r.Invited)
	}
	for _, c := range detail.Capabilities {
		t.Logf("  cap      %-20s %-10s %s", c.Name, c.Phase, c.Hash)
	}
}
