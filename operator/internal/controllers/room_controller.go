package controllers

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// defaultMessagingServer is used when a member lists no explicit matrix account.
const roomSuffix = "-general"

// RoomReconciler materialises one chat room per project.
//
// A room is derived: the project is the owner, and the room exists only as long
// as the project does.
type RoomReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *clients.Platform
}

// Reconcile creates the room, invites the project's reachable people and the
// project agent, and records the room id.
func (r *RoomReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var room v1.Room
	if err := r.Get(ctx, req.NamespacedName, &room); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	var project v1.Project
	if err := r.Get(ctx, types.NamespacedName{Namespace: req.Namespace, Name: req.Namespace}, &project); err != nil {
		return r.failRoom(ctx, &room, fmt.Errorf("project %s: %w", req.Namespace, err))
	}

	msg, err := r.Platform.Messaging(ctx)
	if err != nil {
		return r.failRoom(ctx, &room, err)
	}

	alias := room.Spec.Alias
	if alias == "" {
		// the alias names the scope, not the kind of scope
		alias = req.Namespace + roomSuffix
		if room.Spec.Scope == "subproject" && room.Spec.Subproject != "" {
			alias = req.Namespace + "-" + room.Spec.Subproject
		}
		if room.Spec.Scope == "agent" && room.Spec.Agent != "" {
			alias = req.Namespace + "-" + trimProjectPrefix(room.Spec.Agent, req.Namespace)
		}
	}
	created, err := msg.EnsureRoom(alias, fmt.Sprintf("%s — %s", req.Namespace, room.Spec.Scope),
		"Project room for "+req.Namespace)
	if err != nil {
		return r.failRoom(ctx, &room, err)
	}
	if err := msg.Join(created.ID); err != nil {
		return r.failRoom(ctx, &room, err)
	}
	// assert the room's rules every time: a room created before the policy
	// existed keeps its old rules, and a joinable room is a leak that no later
	// setting repairs
	if err := msg.Harden(created.ID); err != nil {
		return r.failRoom(ctx, &room, err)
	}

	invited := map[string]string{}
	var pending []string
	for _, member := range r.members(ctx, req.Namespace) {
		for _, id := range r.matrixIDs(msg, member) {
			if err := msg.Invite(created.ID, id); err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "not found") {
					// the account appears on first single sign-on login
					pending = append(pending, fmt.Sprintf("%s has not signed in yet", member.Name))
					continue
				}
				room.Status.Phase = v1.PhaseError
				room.Status.Message = fmt.Sprintf("invite %s: %v", id, err)
				_ = r.Status().Update(ctx, &room)
				return ctrl.Result{}, nil
			}
			invited[id] = member.Name
		}
	}
	// an agent is reachable only once its bot account exists; a failed invite is
	// reported, never recorded as if it had succeeded
	var failures []string
	for _, agent := range r.agentsToInvite(ctx, req.Namespace, room.Spec) {
		bot := msg.UserID(agent.Name + "-bot")
		if err := msg.Invite(created.ID, bot); err != nil {
			if strings.Contains(err.Error(), "not found") {
				failures = append(failures, fmt.Sprintf("%s has no account yet", agent.Name))
				continue
			}
			failures = append(failures, fmt.Sprintf("invite %s: %v", bot, err))
			continue
		}
		// an invite alone leaves the bot mute: it is a membership the account
		// must accept, and the account is non-interactive, so accept for it
		if tok := r.agentBotToken(ctx, req.Namespace, agent.Name); tok != "" {
			if err := msg.JoinAs(created.ID, tok); err != nil {
				failures = append(failures, fmt.Sprintf("%s cannot join: %v", agent.Name, err))
				continue
			}
		}
		invited[bot] = agent.Name
	}

	// an agent that should not be here may already be here: a decision about
	// where an agent listens has to be reversible, or the first invite is forever
	if err := r.removeStrayAgents(ctx, msg, created.ID, req.Namespace, room.Spec); err != nil {
		failures = append(failures, err.Error())
	}

	room.Status.Phase = v1.PhaseReady
	room.Status.RoomID = created.ID
	room.Status.Alias = created.Alias
	room.Status.Invited = sortedKeys(invited)
	failures = append(failures, pending...)
	if len(failures) > 0 {
		room.Status.Phase = v1.PhasePending
		room.Status.Message = strings.Join(failures, "; ")
		return ctrl.Result{RequeueAfter: 30 * time.Second}, r.Status().Update(ctx, &room)
	}
	room.Status.Message = ""
	return ctrl.Result{}, r.Status().Update(ctx, &room)
}

// agentBotToken reads the bot's own access token, which the agent controller
// stored when it registered the account.
func (r *RoomReconciler) agentBotToken(ctx context.Context, ns, agent string) string {
	return readSecretData(ctx, r.Client, ns, "agent-"+agent)["matrix_token"]
}

func (r *RoomReconciler) failRoom(ctx context.Context, room *v1.Room, err error) (ctrl.Result, error) {
	room.Status.Phase = v1.PhaseError
	room.Status.Message = err.Error()
	_ = r.Status().Update(ctx, room)
	return ctrl.Result{}, nil
}

// matrixIDs returns the ids to invite for one member: the accounts they declare,
// or — on our own homeserver — the id derived from their handle.
func (r *RoomReconciler) matrixIDs(msg *clients.Messaging, member v1.Member) []string {
	var ids []string
	for _, account := range member.Spec.Accounts {
		if account.Service == "matrix" && account.ID != "" {
			ids = append(ids, account.ID)
		}
	}
	if len(ids) > 0 {
		return ids
	}
	localpart := member.Spec.Principal.Handle
	if i := strings.Index(localpart, "@"); i > 0 {
		localpart = localpart[:i]
	}
	if localpart == "" {
		return nil
	}
	return []string{msg.UserID(localpart)}
}

func (r *RoomReconciler) members(ctx context.Context, ns string) []v1.Member {
	var l v1.MemberList
	if err := r.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Name < l.Items[j].Name })
	return l.Items
}

// agentsToInvite decides which agents belong in a room.
//
// A shell agent is invited to its own room only. It holds a workspace, a git key
// and a namespace role, so it must not be reachable from a shared room where
// anyone who can post can steer it. A chat agent speaks for the project, so it
// belongs in the project room.
func (r *RoomReconciler) agentsToInvite(ctx context.Context, ns string, spec v1.RoomSpec) []v1.Agent {
	all := r.agents(ctx, ns)
	if spec.Scope == "agent" && spec.Agent != "" {
		for _, a := range all {
			if a.Name == spec.Agent {
				return []v1.Agent{a}
			}
		}
		return nil
	}
	var out []v1.Agent
	for _, a := range all {
		if r.isShellAgent(ctx, ns, a) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// removeStrayAgents makes the room's membership match the decision: bots that
// should not be reachable here leave.
func (r *RoomReconciler) removeStrayAgents(ctx context.Context, msg *clients.Messaging, roomID, ns string, spec v1.RoomSpec) error {
	want := map[string]bool{}
	for _, a := range r.agentsToInvite(ctx, ns, spec) {
		want[msg.UserID(a.Name+"-bot")] = true
	}
	for _, a := range r.agents(ctx, ns) {
		id := msg.UserID(a.Name + "-bot")
		if want[id] {
			continue
		}
		tok := r.agentBotToken(ctx, ns, a.Name)
		if tok == "" {
			continue
		}
		// leaving a room you are not in is an error, and not one worth reporting
		_ = msg.Leave(roomID, tok)
	}
	return nil
}

// isShellAgent reports whether an agent runs the shell harness, which decides
// where it may be reachable.
func (r *RoomReconciler) isShellAgent(ctx context.Context, ns string, agent v1.Agent) bool {
	var h v1.Harness
	if err := r.Get(ctx, types.NamespacedName{Namespace: clients.PlatformNamespace, Name: agent.Spec.Harness}, &h); err != nil {
		// unknown harness: treat it as a shell, which is the narrower assumption
		return true
	}
	return h.Spec.Session != "chat"
}

func (r *RoomReconciler) agents(ctx context.Context, ns string) []v1.Agent {
	var l v1.AgentList
	if err := r.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	return l.Items
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// SetupWithManager registers the reconciler.
func (r *RoomReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&v1.Room{}).Complete(r)
}

// trimProjectPrefix drops the project name from an agent name, so a room alias
// reads <project>-<agent> rather than <project>-<project>-<agent>.
func trimProjectPrefix(agent, project string) string {
	return strings.TrimPrefix(agent, project+"-")
}
