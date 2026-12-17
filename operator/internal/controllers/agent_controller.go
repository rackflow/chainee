package controllers

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	v1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// AgentReconciler gives an agent identity, credentials and a running workspace.
type AgentReconciler struct {
	client.Client
	Scheme     *runtime.Scheme
	Platform   *clients.Platform
	NodeIP     string
	Image      string
	DockerHost string // empty means no container runtime for sessions
}

const (
	workspaceDir   = "/workspace"       // HOME, persists
	reposDir       = "/workspace/repos" // one directory per repository
	sessionSSHPort = 2222               // inside the pod; published as a NodePort
	devUID         = 1001               // the unprivileged account the harness runs as
)

// sessionScript runs the harness container: an ssh server for the project's
// humans, then the idle process the agent works in. The server is here, not in a
// sidecar, because a shell must share the container with the harness — same
// filesystem, same environment, same tools.
const sessionScript = `set -e
# sshd refuses a key file whose directory is group- or world-writable, and a
# mounted ConfigMap always is: copy it into the user's home, owned by the user
install -d -m 700 -o dev -g dev /workspace/.ssh
install -m 600 -o dev -g dev /etc/ssh/authorized_keys/authorized_keys /workspace/.ssh/authorized_keys
# a person who logs in lands in the agent's session, not a private shell: the
# point of the session is that everyone works in the same one
cat > /usr/local/bin/chainee-shell <<'SH'
#!/bin/sh
# a client that sends no TERM (or an exotic one) would make tmux refuse to open
# a terminal, and the person would be locked out of their own workspace
export TERM="${TERM:-xterm-256color}"
# tmux in the foreground, not exec: if there is no server or no tty, a plain
# shell is still better than an error. exec would replace this script, so the
# fallback could never run.
if [ -t 0 ] && /usr/bin/tmux attach-session -t agent; then
  exit 0
fi
exec /bin/bash -l
SH
chmod 0755 /usr/local/bin/chainee-shell

ssh-keygen -A >/dev/null
mkdir -p /run/sshd
cat > /etc/ssh/sshd_config.chainee <<CONF
Port ${SSH_PORT:-2222}
PermitRootLogin no
PasswordAuthentication no
PubkeyAuthentication yes
AllowUsers dev
ForceCommand /usr/local/bin/chainee-shell
AuthorizedKeysFile .ssh/authorized_keys
CONF

# the extension reads homeserver, token and room from here; a new token means a
# new matrix device, so the store is keyed by it
mkdir -p /workspace/.matrix-bot
cp /etc/bot/account.json /workspace/.matrix-bot/account.json 2>/dev/null || true
KEY=$(python3 -c 'import hashlib,json;print(hashlib.sha256(json.load(open("/workspace/.matrix-bot/account.json"))["access_token"].encode()).hexdigest()[:16])' 2>/dev/null || echo none)
BOTDIR="/workspace/.matrix-bot/$KEY"
mkdir -p "$BOTDIR"
cp /workspace/.matrix-bot/account.json "$BOTDIR/account.json" 2>/dev/null || true
# the store belongs to one matrix device, and a device that loses it can never
# log in again. Prune only when the key is real: a fallback key would delete the
# live store and leave the bot permanently unable to decrypt.
case "$KEY" in
  ????????????????) for d in /workspace/.matrix-bot/*/; do
      [ "$d" = "$BOTDIR/" ] || rm -rf "$d"
    done ;;
  *) echo "warning: no usable matrix account yet; keeping existing stores" ;;
esac
chmod 700 /workspace/.matrix-bot "$BOTDIR"
chmod 600 "$BOTDIR/account.json" 2>/dev/null || true
chown -R dev:dev /workspace/.pi /workspace/.matrix-bot 2>/dev/null || true

# Skills are content the platform mounts at /skills. Where a runtime looks for
# them is the harness's business, so the copy lives here, beside the same
# treatment given to /specs/AGENTS.md.
if [ -d /skills ]; then
  install -d -m 755 -o dev -g dev "$HOME/.pi/agent/skills"
  cp -r /skills/. "$HOME/.pi/agent/skills/" 2>/dev/null || true
  chown -R dev:dev "$HOME/.pi/agent/skills" 2>/dev/null || true
fi

# The agent runs pi inside tmux, as the unprivileged account, so a human who
# logs in attaches to the same conversation the Matrix extension is feeding.
# tmux is also why a detached person does not stop the agent.
# A crashed agent must not take its evidence with it. The session is created
# first, told to keep a dead pane, and only then given pi: if pi exits, whoever
# attaches reads the error instead of finding an empty session.
T="setpriv --reuid=dev --regid=dev --clear-groups env HOME=/workspace PI_DOCKER_BOT_DIR=$BOTDIR /usr/bin/tmux"
# the session and its only window are both "agent": one name for the thing a
# person attaches to, whether they name a session or a window
$T new-session -d -s agent -n agent -c /workspace "sleep 600"
$T set-option -t agent remain-on-exit on
$T set-option -t agent status off
$T respawn-pane -k -t agent "pi --session-id ${AGENT_NAME} -e /opt/matrix-notify/index.ts"

# the server needs root to authenticate and fork; the session it grants is the
# dev account, whose home is the workspace
/usr/sbin/sshd -e -f /etc/ssh/sshd_config.chainee
exec sleep infinity`

// chatScript runs the harness container for a conversation: no ssh server, no
// shell, no repository. Pi runs as the session's main process, in RPC mode, with
// the Matrix extension attached, so a message in the room is its input.
//
// Two things must survive a restart or the agent is not the same agent: the
// session directory (its history) and the Matrix crypto store (its device
// identity — losing it while keeping the device name leaves the bot unable to
// decrypt anything, permanently). Both live on the persistent volume.
const chatScript = `set -e
export HOME=/workspace
export PI_CODING_AGENT_SESSION_DIR=/workspace/.pi/agent/sessions
cd $HOME
# one directory per matrix device: the sync and crypto stores belong to the
# device that created them, and a device whose store is lost can never log in
# again. The token identifies the device, so a new token gets a clean directory
# without deleting anything.
KEY=$(python3 -c 'import hashlib,json;print(hashlib.sha256(json.load(open("/etc/bot/account.json"))["access_token"].encode()).hexdigest()[:16])')
ROOT=/workspace/.matrix-bot
BOTDIR="$ROOT/$KEY"
mkdir -p "$BOTDIR"
cp /etc/bot/account.json "$BOTDIR/account.json"
# stale directories are not harmless: they hold logs and sync tokens from earlier
# devices, and a reader that finds the wrong one draws confident wrong
# conclusions. Keep the one in use and nothing else.
for d in "$ROOT"/*/; do
  [ "$d" = "$BOTDIR/" ] || rm -rf "$d"
done
# earlier versions wrote the store directly into $ROOT; those loose files are the
# ones a reader finds first, and they describe a device that no longer exists
find "$ROOT" -maxdepth 1 -type f \! -name '.keep' -delete
chmod 700 "$BOTDIR/matrix-crypto" 2>/dev/null || true
# the token is a credential: only the account that runs pi may read it
chmod 700 "$ROOT" "$BOTDIR"
chmod 600 "$BOTDIR/account.json"
chown -R dev:dev /workspace/.pi "$ROOT"
# Skills are content the platform mounts at /skills. Where a runtime looks for
# them is the harness's business, so the copy lives here, beside the same
# treatment given to /specs/AGENTS.md.
if [ -d /skills ]; then
  install -d -m 755 -o dev -g dev "$HOME/.pi/agent/skills"
  cp -r /skills/. "$HOME/.pi/agent/skills/" 2>/dev/null || true
  chown -R dev:dev "$HOME/.pi/agent/skills" 2>/dev/null || true
fi

# A conversation remembers what it concluded under the behaviour it had at the
# time, and those memories are what it argues from later. It will deny a
# permission it now has because it remembers being refused, or repeat a claim the
# specs have since contradicted. So a changed behaviour starts a new
# conversation: the old one is kept, marked as belonging to the revision that
# shaped it, and no longer resumed.
MARK="$HOME/.pi/agent/.chat-revision"
if [ "$(cat "$MARK" 2>/dev/null)" != "${REVISION}" ]; then
  for old in "$PI_CODING_AGENT_SESSION_DIR"/*chat*.jsonl; do
    [ -e "$old" ] || continue
    mv "$old" "${old%.jsonl}.retired.jsonl" 2>/dev/null || true
  done
  printf '%s' "${REVISION}" > "$MARK" 2>/dev/null || true
fi
# rpc mode treats stdin EOF as "shut down", and a container's stdin is /dev/null,
# so pi would exit seconds after starting. A fifo nobody writes to never reports
# EOF: the process lives exactly as long as the container does.
PIPE=/run/pi-input
rm -f "$PIPE"; mkfifo "$PIPE"; chown dev:dev "$PIPE"
exec 9<>"$PIPE"
setsid setpriv --reuid=dev --regid=dev --clear-groups env \
  HOME=/workspace \
  PI_CODING_AGENT_SESSION_DIR=/workspace/.pi/agent/sessions \
  PI_DOCKER_BOT_DIR="$BOTDIR" \
  pi --mode rpc --session-id chat -e /opt/matrix-notify/index.ts < "$PIPE" &
wait $!`

// Reconcile converges identity, credentials, spec bundle and the workload.
func (r *AgentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var agent v1.Agent
	if err := r.Get(ctx, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	ctxNS := req.Namespace
	handle := agent.Name + "@factory.local"
	username := agent.Name

	var tpl v1.Template
	if err := r.Get(ctx, types.NamespacedName{Namespace: clients.PlatformNamespace, Name: agent.Spec.Template}, &tpl); err != nil {
		return r.failAgent(ctx, &agent, fmt.Errorf("template %q: %w", agent.Spec.Template, err))
	}
	var harness v1.Harness
	if agent.Spec.Harness == "" {
		return r.failAgent(ctx, &agent, fmt.Errorf("agent %q has no harness: behaviour is not execution", agent.Name))
	}
	if err := r.Get(ctx, types.NamespacedName{Namespace: clients.PlatformNamespace, Name: agent.Spec.Harness}, &harness); err != nil {
		return r.failAgent(ctx, &agent, fmt.Errorf("harness %q: %w", agent.Spec.Harness, err))
	}
	image := r.Image
	if img, err := r.Platform.RuntimeImage(ctx, harness.Spec.Runtime); err == nil && img != "" {
		image = img
	}

	// identity
	id, err := r.Platform.Identity(ctx)
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	_, _, err = id.EnsureUser(handle, "")
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}

	// forge account + key
	forge, err := r.Platform.Forge(ctx)
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	teamID, err := forge.EnsureTeam(ctxNS, ctxNS+"-devs", "write")
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	login, err := forge.EnsureUser(username, handle, "agent-"+randomHex(8))
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	username = login
	if err := forge.AddTeamMember(teamID, username); err != nil {
		return r.failAgent(ctx, &agent, err)
	}

	chat := harness.Spec.Session == "chat"

	// every agent gets a chat account. A shell agent speaks in its own room, so
	// the people who share its workspace can also reach it from anywhere; a chat
	// agent speaks in the project's room, since it is there for the whole project.
	if msg, err := r.Platform.Messaging(ctx); err == nil {
		if err := r.ensureBotAccount(ctx, msg, agent.Name, ctxNS); err != nil {
			return r.failAgent(ctx, &agent, err)
		}
		if !chat {
			if err := r.ensureAgentRoom(ctx, &agent); err != nil {
				return r.failAgent(ctx, &agent, err)
			}
		}
		// the room is created by its own reconciler, so it may not exist yet
		if ok, err := r.ensureBotAccountFile(ctx, &agent, msg, chat); err != nil {
			return r.failAgent(ctx, &agent, err)
		} else if !ok {
			agent.Status.Phase = v1.PhasePending
			agent.Status.Message = "waiting for the room"
			return ctrl.Result{RequeueAfter: 15 * time.Second}, r.Status().Update(ctx, &agent)
		}
	}

	// credentials
	secretName := "agent-" + agent.Name
	privPEM, pubKey, err := r.ensureKeyPair(ctx, ctxNS, secretName)
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	_ = privPEM
	if err := forge.EnsureSSHKey(username, "chainee-"+ctxNS+"-"+agent.Name, pubKey); err != nil {
		return r.failAgent(ctx, &agent, err)
	}

	// specs
	specHash, err := r.ensureSpecs(ctx, ctxNS, tpl, agent.Spec.Specs)
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	// skills are content like specs: resolved by the platform, mounted where the
	// harness can find them, and part of the revision so a changed skill is a
	// changed agent
	skillHash, skillCM, skillData, err := r.ensureSkills(ctx, &agent)
	if err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	// the revision is the whole resolved agent: behaviour, execution, specs,
	// skills, and the entrypoint script the operator generates. The script is
	// part of the workload, so a change to it must replace the pod.
	scriptSum := sha256.Sum256([]byte(sessionScript + chatScript))
	revision := revisionHash(tpl.Spec, harness.Spec, specHash, image,
		skillHash, hex.EncodeToString(scriptSum[:])[:12])

	if err := r.ensureSessionKeys(ctx, &agent); err != nil {
		return r.failAgent(ctx, &agent, err)
	}

	// a chat agent reads the namespace to answer questions about it; the identity
	// it does that with is its own, namespaced and read-only
	if harness.Spec.Session == "chat" {
		if err := r.ensureReadAccess(ctx, &agent); err != nil {
			return r.failAgent(ctx, &agent, err)
		}
		if err := r.ensureDocs(ctx, ctxNS); err != nil {
			return r.failAgent(ctx, &agent, err)
		}
	}

	// workload
	if err := r.ensureStatefulSet(ctx, &agent, image, secretName, specHash, skillCM, skillData, revision, handle, tpl, harness); err != nil {
		return r.failAgent(ctx, &agent, err)
	}
	// a chat agent has no shell, so it publishes no port and needs no firewall
	// rule: the room is its only way in
	var port int32
	if harness.Spec.Session != "chat" {
		port, err = r.ensureSSHService(ctx, &agent)
		if err != nil {
			return r.failAgent(ctx, &agent, err)
		}
	}

	agent.Status.Phase = v1.PhaseReady
	agent.Status.SpecHash = specHash
	agent.Status.Revision = revision
	agent.Status.SSHPort = port
	agent.Status.Workspace = ctxNS + "/" + agent.Name
	agent.Status.Message = "" // status carries state; the subject id belongs to the Member
	return ctrl.Result{}, r.Status().Update(ctx, &agent)
}

func (r *AgentReconciler) failAgent(ctx context.Context, a *v1.Agent, err error) (ctrl.Result, error) {
	a.Status.Phase = v1.PhaseError
	a.Status.Message = err.Error()
	_ = r.Status().Update(ctx, a)
	return ctrl.Result{}, err
}

func (r *AgentReconciler) ensureKeyPair(ctx context.Context, ns, name string) (string, string, error) {
	var existing corev1.Secret
	err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, &existing)
	if err == nil {
		// the secret may exist for another reason (the chat token is created
		// first); a missing key is not an error, it is work to do
		if priv := string(existing.Data["id_ed25519"]); priv != "" {
			signer, perr := ssh.ParsePrivateKey([]byte(priv))
			if perr != nil {
				return "", "", fmt.Errorf("stored key for %s is unreadable: %w", name, perr)
			}
			return priv, string(ssh.MarshalAuthorizedKey(signer.PublicKey())), nil
		}
	} else if !apierrors.IsNotFound(err) {
		return "", "", err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return "", "", err
	}
	pemBlock, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return "", "", err
	}
	pemText := strings.TrimSpace(string(pemEncoded(pemBlock)))
	// merge, so a secret created earlier by another step keeps its contents
	if err := mergeSecret(ctx, r.Client, ns, name,
		map[string]string{"id_ed25519": pemText + "\n"}); err != nil {
		return "", "", err
	}
	_ = pub
	return pemText + "\n", string(ssh.MarshalAuthorizedKey(signer.PublicKey())), nil
}

// ensureDocs clones the platform documentation into a ConfigMap mounted at /doc
// on every chat agent. It is separate from the specs: specs say how the agent
// behaves, docs say what the platform is. An agent that can answer "how does
// this work" has to have been given the answer.
//
// One ConfigMap per project namespace, shared by every chat agent in it and
// refreshed on each reconcile, which is what makes it a recent clone.
func (r *AgentReconciler) ensureDocs(ctx context.Context, ns string) error {
	target, user, pass, err := r.Platform.Docs(ctx)
	if err != nil {
		// no docs provider is not a failure: the agent simply has nothing to read
		return nil
	}
	dir, err := os.MkdirTemp("", "docs-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command("git", "clone", "--depth", "1", target, dir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if user != "" {
		// credentials in the URL keep them out of argv
		cmd.Args = []string{"git", "clone", "--depth", "1", withCredentials(target, user, pass), dir}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clone docs %s: %v: %s", target, err, truncateStr(string(out), 200))
	}

	data := map[string]string{}
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// a ConfigMap key cannot contain a slash
		data[strings.ReplaceAll(rel, "/", "_")] = string(content)
		return nil
	})
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}

	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "factory-doc", Namespace: ns,
		Labels: map[string]string{"factory/doc": "true"},
	}, Data: data}

	var existing corev1.ConfigMap
	err = r.Get(ctx, types.NamespacedName{Namespace: ns, Name: cm.Name}, &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, cm)
	}
	if err != nil {
		return err
	}
	if maps.Equal(existing.Data, cm.Data) {
		return nil
	}
	existing.Data = cm.Data
	return r.Update(ctx, &existing)
}

// cloneSource clones one SpecSource into dir, rewriting ssh into an
// authenticated https URL when the platform holds forge credentials. Shared by
// specs and skills: both are git content resolved by the platform.
func (r *AgentReconciler) cloneSource(ctx context.Context, src v1.SkillSource, dir string) error {
	ref := src.Ref
	if ref == "" {
		ref = "main"
	}
	target := src.URL
	if u, err := url.Parse(target); err == nil && u.Scheme == "ssh" {
		if base, user, pass, err := r.Platform.ForgeCreds(ctx); err == nil {
			if b, err := url.Parse(base); err == nil {
				b.User = url.UserPassword(user, pass)
				b.Path = u.Path
				target = b.String()
			}
		}
	}
	cmd := exec.Command("git", "clone", "--depth", "1", "--branch", ref, target, dir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clone %s: %v: %s", src.URL, err, truncateStr(string(out), 200))
	}
	return nil
}

// ensureSpecs materialises the resolved spec bundle and returns its hash.
//
// The layers are the template's first, then the agent's own: a later layer wins,
// so an agent specialises its template and the order is the precedence. The
// template stays the company's word; the agent's layers are written by a
// maintainer or by an agent holding a capability that grants it, and every write
// is attributable — through the audit trail, not through this function.
func (r *AgentReconciler) ensureSpecs(ctx context.Context, ns string, tpl v1.Template, own []v1.SpecSource) (string, error) {
	var b strings.Builder
	layers := append(append([]v1.SpecSource{}, tpl.Spec.Specs...), own...)
	for _, src := range layers {
		dir, err := os.MkdirTemp("", "spec-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		if err := r.cloneSource(ctx, v1.SkillSource{URL: src.URL, Ref: src.Ref, Path: src.Path}, dir); err != nil {
			return "", err
		}
		entries, err := filepath.Glob(filepath.Join(dir, src.Path, "*.md"))
		if err != nil {
			return "", err
		}
		sort.Strings(entries)
		b.WriteString("<!-- layer: " + src.Layer + " -->\n")
		for _, e := range entries {
			content, err := os.ReadFile(e)
			if err != nil {
				return "", err
			}
			b.Write(content)
			b.WriteString("\n")
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	hash := hex.EncodeToString(sum[:])[:12]
	cm := corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "factory-spec-" + hash, Namespace: ns,
			Labels: map[string]string{"factory/spec-hash": hash}},
		Data: map[string]string{"AGENTS.md": b.String()},
	}
	var existing corev1.ConfigMap
	if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: cm.Name}, &existing); err != nil {
		if !apierrors.IsNotFound(err) {
			return "", err
		}
		if err := r.Create(ctx, &cm); err != nil {
			return "", err
		}
	}
	return hash, nil
}

func (r *AgentReconciler) ensureStatefulSet(ctx context.Context, agent *v1.Agent, image, secretName, specHash, skillCM string, skillData map[string]string, revision, handle string,
	tpl v1.Template, harness v1.Harness) error {
	replicas := agent.Spec.Replicas
	if replicas < 1 {
		replicas = 1
	}
	var repos v1.RepositoryList
	if err := r.List(ctx, &repos, client.InNamespace(agent.Namespace)); err != nil {
		return err
	}
	names := make([]string, 0, len(repos.Items))
	for _, repo := range repos.Items {
		names = append(names, repo.Name)
	}
	sort.Strings(names)
	chat := harness.Spec.Session == "chat"
	// a chat agent has no repository and no credentials to reach one
	clone := cloneBlock(names, agent.Namespace, r.NodeIP)
	if !chat {
		clone += r.upstreamBlock(ctx, repos.Items)
	}
	if chat {
		clone = ": # a chat agent clones nothing"
	}
	prep := fmt.Sprintf(`set -e
export HOME=%s
export GIT_SSH_COMMAND='ssh -i %s/.ssh/id_ed25519 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null'
mkdir -p "$HOME/.ssh" "$HOME/.pi/agent" %s
cp /creds/id_ed25519 "$HOME/.ssh/id_ed25519" && chmod 600 "$HOME/.ssh/id_ed25519"
printf 'Host *\n  StrictHostKeyChecking no\n  UserKnownHostsFile /dev/null\n' > "$HOME/.ssh/config"
chmod 600 "$HOME/.ssh/config"
cp /piauth/auth.json "$HOME/.pi/agent/auth.json" 2>/dev/null || true
cp /specs/AGENTS.md "$HOME/.pi/agent/AGENTS.md"
if [ ! -d "$HOME/.pi/agent/npm" ]; then cp -r /opt/pi-home/.pi/agent/npm "$HOME/.pi/agent/" 2>/dev/null || true; fi
printf '{"defaultProvider":"%%s","defaultModel":"%%s","packages":["npm:pi-nanogpt"]}' "%s" "%s" > "$HOME/.pi/agent/settings.json"
# the gateway is the provider: the model's base URL points there, and the key
# the agent holds is the gateway's, not the upstream's. The upstream credential
# stays in the gateway's secret, where the agent cannot read it.
# The key is a token the directory issues to this project alone: the agent
# exchanges the project's client credential for it, the gateway validates it
# against the issuer's keys, and the bucket is the project it was issued to.
GATEWAY_TOKEN=$(curl -sf -u "$GATEWAY_CLIENT_ID:$GATEWAY_CLIENT_SECRET" \
  -d grant_type=client_credentials "$GATEWAY_TOKEN_URL" | jq -r '.access_token // empty')
if [ -z "$GATEWAY_TOKEN" ]; then
  echo "warning: no gateway token for project $(basename "$HOME"); the project credential may be wrong" >&2
  GATEWAY_TOKEN="$GATEWAY_CLIENT_ID"
fi
printf '{"nanogpt":{"type":"api_key","key":"%%s"}}' "$GATEWAY_TOKEN" > "$HOME/.pi/agent/auth.json"
git config --global user.name %s
git config --global user.email %s
git config --global core.sshCommand "ssh -i $HOME/.ssh/id_ed25519 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null"
# credentials belong to each clone, not to the workspace. A global helper
# from an earlier version points at a file that no longer exists, and a
# helper that errors stops git before the right one is tried.
for k in $(git config --global --name-only --get-regexp "^credential[.]" 2>/dev/null); do
  git config --global --unset-all "$k" 2>/dev/null || true
done
%s
# prepare runs as root, so its global git config is root's. The workspace is the
# dev account's home: the git identity and a clone made here belong to it.
chown -R dev:dev %s
su -s /bin/sh dev -c "git config --global user.name '%s'; git config --global user.email '%s'" 2>/dev/null || true
# the clones were made by root; without this git refuses to touch them
git config --global --add safe.directory '*' 2>/dev/null || true
su -s /bin/sh dev -c 'git config --global --add safe.directory "*"' 2>/dev/null || true
# the workspace is the home directory, and sshd refuses a home it considers
# writable by others: the owner keeps full access, nobody else gets any
chmod 755 %s
true`, workspaceDir, workspaceDir, reposDir, provider(), gatewayModel(firstNonEmpty(tpl.Spec.Model, model())), agent.Name, handle, clone, workspaceDir, agent.Name, handle, workspaceDir)

	// a chat agent is reachable through the room only: no ssh server, so no
	// port, no key file and no NodePort behind a firewall rule
	entrypoint, sshPorts, mounts := sessionScript, []corev1.ContainerPort{{Name: "ssh", ContainerPort: sessionSSHPort}}, []corev1.VolumeMount{
		{Name: "workspace", MountPath: workspaceDir},
		{Name: "specs", MountPath: "/specs", ReadOnly: true},
		{Name: "authkeys", MountPath: "/etc/ssh/authorized_keys", ReadOnly: true},
	}
	// every agent speaks through the same extension; only a chat agent drops the
	// shell, the repository and the credentials that go with them
	mounts = append(mounts, corev1.VolumeMount{
		Name: "bot", MountPath: "/etc/bot", ReadOnly: true})
	if skillCM != "" {
		// the platform's path, not a runtime's: the harness entrypoint decides
		// where its runtime looks for skills
		mounts = append(mounts, corev1.VolumeMount{Name: "skills", MountPath: "/skills", ReadOnly: true})
	}
	if chat {
		entrypoint, sshPorts = chatScript, nil
		mounts = []corev1.VolumeMount{
			{Name: "workspace", MountPath: workspaceDir},
			{Name: "specs", MountPath: "/specs", ReadOnly: true},
			{Name: "bot", MountPath: "/etc/bot", ReadOnly: true},
			// what the platform is, so the agent can explain it
			{Name: "doc", MountPath: "/doc", ReadOnly: true},
		}
		if skillCM != "" {
			mounts = append(mounts, corev1.VolumeMount{Name: "skills", MountPath: "/skills", ReadOnly: true})
		}
	}

	// a shell has no reason to reach the API, and no business reading a token
	var podSecurity *corev1.PodSecurityContext
	serviceAccountName := ""
	if chat {
		podSecurity = &corev1.PodSecurityContext{FSGroup: ptr(int64(devUID))}
		serviceAccountName = agent.Name
	}

	labels := map[string]string{
		"factory/agent": agent.Name, "factory/project": agent.Namespace,
		"factory/spec-hash": specHash, "factory/revision": revision,
	}
	sts := appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: agent.Name, Namespace: agent.Namespace, Labels: labels,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: v1.GroupVersion.String(), Kind: "Agent",
				Name: agent.Name, UID: agent.UID,
			}},
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas:    &replicas,
			ServiceName: agent.Name,
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"factory/agent": agent.Name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					// the service account token is 0600 root:root; fsGroup makes it
					// readable by the unprivileged account pi runs as, without
					// running anything as root
					SecurityContext:    podSecurity,
					ServiceAccountName: serviceAccountName,
					InitContainers: []corev1.Container{{
						Name: "prep", Image: image, ImagePullPolicy: corev1.PullAlways,
						Command:         []string{"bash", "-c", prep},
						SecurityContext: &corev1.SecurityContext{RunAsUser: ptr(int64(0))},
						Env: []corev1.EnvVar{
							{Name: "HOME", Value: "/home/dev"},
							// the project's gateway credential, read from the secret the
							// project reconciler wrote into this namespace
							{Name: "GATEWAY_CLIENT_ID", ValueFrom: &corev1.EnvVarSource{
								SecretKeyRef: &corev1.SecretKeySelector{
									LocalObjectReference: corev1.LocalObjectReference{Name: gatewayCredentialSecret},
									Key:                  "client_id",
								},
							}},
							{Name: "GATEWAY_CLIENT_SECRET", ValueFrom: &corev1.EnvVarSource{
								SecretKeyRef: &corev1.SecretKeySelector{
									LocalObjectReference: corev1.LocalObjectReference{Name: gatewayCredentialSecret},
									Key:                  "client_secret",
								},
							}},
							{Name: "GATEWAY_TOKEN_URL", Value: gatewayTokenURL(readSecretData(ctx, r.Client, agent.Namespace, gatewayCredentialSecret))},
						},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "creds", MountPath: "/creds", ReadOnly: true},
							{Name: "piauth", MountPath: "/piauth", ReadOnly: true},
							{Name: "specs", MountPath: "/specs", ReadOnly: true},
							{Name: "workspace", MountPath: workspaceDir},
						},
					}},
					Containers: []corev1.Container{{
						// sshd runs here, in the same container as the harness: a
						// shell must land in the environment the agent works in,
						// not in a neighbour that merely shares the volume
						Name: "dev", Image: image, ImagePullPolicy: corev1.PullAlways,
						Command:         []string{"bash", "-c", entrypoint},
						SecurityContext: &corev1.SecurityContext{RunAsUser: ptr(int64(0))},
						Ports:           sshPorts,
						Env: []corev1.EnvVar{
							{Name: "HOME", Value: workspaceDir},
							// the model provider is the gateway: the pi-nanogpt
							// extension reads its base URL from the environment, and
							// the agent never reaches the provider directly
							{Name: "OPENAI_BASE_URL", Value: gatewayBase() + "/v1"},
							{Name: "GIT_AUTHOR_NAME", Value: agent.Name},
							{Name: "GIT_AUTHOR_EMAIL", Value: handle},
							{Name: "GIT_COMMITTER_NAME", Value: agent.Name},
							{Name: "GIT_COMMITTER_EMAIL", Value: handle},
							{Name: "DOCKER_HOST", Value: r.DockerHost},
							{Name: "SSH_PORT", Value: fmt.Sprint(sessionSSHPort)},
							// the chat entrypoint retires a conversation when this changes
							{Name: "REVISION", Value: revision},
							// the pi session name, so a restart resumes this agent
							{Name: "AGENT_NAME", Value: agent.Name},
						},
						Resources:    harnessResources(harness.Spec),
						VolumeMounts: mounts,
					}},
					Volumes: append([]corev1.Volume{
						{Name: "creds", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
							SecretName: secretName, DefaultMode: ptr(int32(0o400)),
							Items: []corev1.KeyToPath{{Key: "id_ed25519", Path: "id_ed25519"}}}}},
						{Name: "piauth", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
							SecretName: "factory-pi-auth", DefaultMode: ptr(int32(0o444))}}},
						{Name: "authkeys", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: "session-keys-" + agent.Name}}}},
						{Name: "specs", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: "factory-spec-" + specHash}}}},
					}, append(append(botVolume(agent.Name), docVolume(chat)...), skillVolume(skillCM, skillItems(skillData))...)...),
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
				ObjectMeta: metav1.ObjectMeta{Name: "workspace"},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{corev1.ResourceStorage: resourceQuantity(harnessStorage(harness.Spec))},
					},
				},
			}},
		},
	}
	var found appsv1.StatefulSet
	err := r.Get(ctx, types.NamespacedName{Namespace: agent.Namespace, Name: agent.Name}, &found)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, &sts)
	}
	if err != nil {
		return err
	}
	found.Spec = sts.Spec
	found.Labels = sts.Labels
	return r.Update(ctx, &found)
}

// botVolume is the chat account the extension reads: homeserver, token, room.
// It comes from the Secret the agent controller already wrote, so the token has
// exactly one source. A shell agent gets nothing.
func botVolume(agentName string) []corev1.Volume {
	return []corev1.Volume{{Name: "bot", VolumeSource: corev1.VolumeSource{
		Secret: &corev1.SecretVolumeSource{SecretName: "agent-" + agentName, DefaultMode: ptr(int32(0o444)),
			Items: []corev1.KeyToPath{{Key: "account.json", Path: "account.json"}}}}}}
}

// skillVolume mounts capability content at the platform's path. The harness is
// what puts it where its runtime looks; this function does not know which
// runtime that is.
func skillVolume(cm string, items []corev1.KeyToPath) []corev1.Volume {
	if cm == "" {
		return nil
	}
	return []corev1.Volume{{Name: "skills", VolumeSource: corev1.VolumeSource{
		ConfigMap: &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: cm},
			// the key is flattened because a ConfigMap allows no slash; this
			// restores the directory structure the skill expects
			Items: items}}}}
}

// skillItems turns flattened ConfigMap keys back into paths:
// "capability__SKILL.md" -> "capability/SKILL.md".
func skillItems(data map[string]string) []corev1.KeyToPath {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]corev1.KeyToPath, 0, len(keys))
	for _, k := range keys {
		out = append(out, corev1.KeyToPath{Key: k, Path: strings.ReplaceAll(k, "__", "/")})
	}
	return out
}

// docVolume mounts the platform documentation read-only. Only a chat agent gets
// one: a shell agent has a human in it who can read the same material.
func docVolume(chat bool) []corev1.Volume {
	if !chat {
		return nil
	}
	return []corev1.Volume{{Name: "doc", VolumeSource: corev1.VolumeSource{
		ConfigMap: &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: "factory-doc"},
			// a project with no docs provider still starts: the mount is empty
			// rather than a crash loop
			Optional: ptr(true)}}}}
}

// upstreamBlock keeps one remote per imported repository, pointing where the
// code actually lives, and removes any upstream remote that no longer
// corresponds to a repository. The Repository is the source of truth: changing
// its URL changes the remote, and deleting it deletes the remote, because a
// stale second remote is a place someone will eventually push work to by mistake.
func (r *AgentReconciler) upstreamBlock(ctx context.Context, repos []v1.Repository) string {
	var b strings.Builder
	wanted := map[string]bool{}

	for _, repo := range repos {
		if repo.Spec.URL == "" {
			continue
		}
		u, err := url.Parse(repo.Spec.URL)
		if err != nil || u.Host == "" {
			continue
		}
		clean := *u
		clean.User = nil
		remote := upstreamRemote(repo.Spec.URL)
		wanted[remote] = true

		if repo.Spec.CredentialsRef != "" {
			creds := readSecretData(ctx, r.Client, repo.Namespace, repo.Spec.CredentialsRef)
			user, pass, cerr := repoCredentials(creds)
			if cerr == nil {
				// One credential per repository, configured on that repository.
				// Keying by host would make two repositories from the same forge
				// share one file, and the second would overwrite the first's
				// token — which fails as a 403 that looks like a bad token.
				fmt.Fprintf(&b, `CRED=$HOME/.git-credentials.d/%s
install -d -m 700 "$(dirname "$CRED")"
printf 'username=%%s\npassword=%%s\n' %q %q > "$CRED"
chmod 600 "$CRED"
chown dev:dev "$CRED"
if [ -d %s/%s/.git ]; then
  git -C %s/%s config "credential.https://%s.helper" "!f() { cat $CRED; }; f"
fi
`, repo.Name, user, pass, reposDir, repo.Name, reposDir, repo.Name, u.Host)
			}
		}
		fmt.Fprintf(&b, `if [ -d %s/%s/.git ]; then
  git -C %s/%s remote get-url %s >/dev/null 2>&1 \
    && git -C %s/%s remote set-url %s %q \
    || git -C %s/%s remote add %s %q
fi
`, reposDir, repo.Name, reposDir, repo.Name, remote,
			reposDir, repo.Name, remote, clean.String(),
			reposDir, repo.Name, remote, clean.String())
	}

	// remove upstream remotes that no repository claims any more, and credential
	// files nothing refs. Files are named per repository now, so the two lists
	// differ: a repository may have a remote without a credential, or the other
	// way round while it reconciles.
	var keep, keepCreds []string
	for k := range wanted {
		keep = append(keep, k)
	}
	for _, repo := range repos {
		if repo.Spec.CredentialsRef != "" && repo.Spec.URL != "" {
			keepCreds = append(keepCreds, repo.Name)
		}
	}
	sort.Strings(keep)
	sort.Strings(keepCreds)
	fmt.Fprintf(&b, `for d in %s/*/.git; do
  [ -d "$d" ] || continue
  for r in $(git -C "$d/.." remote); do
    case "$r" in
      upstream-*) case " %s " in *" $r "*) ;; *) git -C "$d/.." remote remove "$r" || true;; esac;;
    esac
  done
done
for f in "$HOME"/.git-credentials.d/*; do
  [ -e "$f" ] || continue
  case " %s " in *" $(basename "$f") "*) ;; *) rm -f "$f";; esac
done
`, reposDir, strings.Join(keep, " "), strings.Join(keepCreds, " "))
	return b.String()
}

// upstreamRemote names the remote for a source URL. The host is part of the name
// so two imported repositories from different places cannot collide, and the name
// is derived from the URL only, so a reconcile recognises its own work.
func upstreamRemote(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return "upstream"
	}
	return "upstream-" + strings.NewReplacer(".", "-", ":", "-").Replace(u.Hostname())
}

// cloneBlock clones every repository of the project into the workspace, once.
func cloneBlock(names []string, project, nodeIP string) string {
	if len(names) == 0 {
		return ": # no repositories to clone"
	}
	var b strings.Builder
	for _, name := range names {
		url := fmt.Sprintf("ssh://git@%s:2222/%s/%s.git", nodeIP, project, name)
		// A repository that cannot be fetched is a warning, not a failure. The
		// workspace exists so a person can work in it; denying them a shell
		// because one clone is broken turns a small problem into a stopped
		// project. The agent sees the missing directory and can say so.
		fmt.Fprintf(&b, `if [ ! -d %s/%s/.git ]; then git clone %s %s/%s || echo "warning: %s could not be cloned"; else (cd %s/%s && git fetch --quiet origin || echo "warning: %s could not be refreshed"); fi
`, reposDir, name, url, reposDir, name, name, reposDir, name, name)
	}
	return b.String()
}

// ensureBotAccountFile writes the account.json the Matrix extension reads. It
// reports whether the room was known yet: the bot can exist before the room, and
// the agent is not usable until both do.
func (r *AgentReconciler) ensureBotAccountFile(ctx context.Context, agent *v1.Agent, msg *clients.Messaging, chat bool) (bool, error) {
	var rooms v1.RoomList
	if err := r.List(ctx, &rooms, client.InNamespace(agent.Namespace)); err != nil {
		return false, err
	}
	// a shell agent has a room of its own; a chat agent speaks for the project
	var roomID string
	for _, room := range rooms.Items {
		if room.Status.RoomID == "" {
			continue
		}
		if chat && room.Spec.Scope != "agent" {
			roomID = room.Status.RoomID
			break
		}
		if !chat && room.Spec.Scope == "agent" && room.Spec.Agent == agent.Name {
			roomID = room.Status.RoomID
			break
		}
	}
	if roomID == "" {
		return false, nil
	}
	token := readSecretData(ctx, r.Client, agent.Namespace, "agent-"+agent.Name)["matrix_token"]
	if token == "" {
		return false, nil
	}
	// Who may speak to the agent: the project's people, the same list for every
	// agent. Membership is what decides reach, and Member.spec.role is a label,
	// not a permission: it is read by nothing else in the platform, so using it
	// here would invent an access rule that exists nowhere else.
	var members v1.MemberList
	if err := r.List(ctx, &members, client.InNamespace(agent.Namespace)); err != nil {
		return false, err
	}
	var owners []string
	for _, m := range members.Items {
		for _, a := range m.Spec.Accounts {
			if a.Service == "matrix" && a.ID != "" {
				owners = append(owners, a.ID)
			}
		}
	}
	sort.Strings(owners)
	// owner is the single address the extension compares against; owners is the
	// list. Writing the joined list into owner makes no sender ever match.
	if len(owners) == 0 {
		return false, nil
	}
	account := map[string]any{
		"homeserver":   msg.BaseURL,
		"access_token": token,
		"room_id":      roomID,
		"owner":        owners[0],
		"owners":       strings.Join(owners, ","),
		// every agent waits to be mentioned. Unprompted speech is not offered:
		// an agent that talks to a room on its own initiative cannot be trusted
		// with a workspace, a token, or a namespace.
		"address_only": "true",
		"user_id":      msg.UserID(agent.Name + "-bot"),
	}
	blob, err := json.Marshal(account)
	if err != nil {
		return false, err
	}
	// one file per agent, in the agent's own secret: a shared name would hand
	// every agent the same bot token
	return true, mergeSecret(ctx, r.Client, agent.Namespace, "agent-"+agent.Name,
		map[string]string{"account.json": string(blob)})
}

// ensureAgentRoom declares the room a shell agent speaks in: <project>-<agent>.
// It is derived, like the workload: the agent is the reason the room exists, and
// its id is recorded in the room's status for anyone who needs to find it.
func (r *AgentReconciler) ensureAgentRoom(ctx context.Context, agent *v1.Agent) error {
	room := &v1.Room{ObjectMeta: metav1.ObjectMeta{
		Name: agent.Name, Namespace: agent.Namespace,
		Labels: map[string]string{"factory/agent": agent.Name},
		OwnerReferences: []metav1.OwnerReference{{
			APIVersion: v1.GroupVersion.String(), Kind: "Agent",
			Name: agent.Name, UID: agent.UID}}},
		Spec: v1.RoomSpec{Scope: "agent", Agent: agent.Name}}
	err := r.Create(ctx, room)
	if err == nil || !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// ensureBotAccount registers the agent's chat account once and stores its token.
func (r *AgentReconciler) ensureBotAccount(ctx context.Context, msg *clients.Messaging, name, ns string) error {
	secretName := "agent-" + name
	// a stored token is checked, not trusted: it dies with the homeserver that
	// issued it, and a homeserver reset leaves every agent silently mute while
	// its Secret still looks healthy
	if tok := readSecretData(ctx, r.Client, ns, secretName)["matrix_token"]; tok != "" {
		if _, err := msg.Whoami(tok); err == nil {
			return nil
		}
	}
	token, err := msg.RegisterBot(name + "-bot")
	if err != nil {
		return fmt.Errorf("chat account for %s: %w", name, err)
	}
	return mergeSecret(ctx, r.Client, ns, secretName, map[string]string{"matrix_token": token})
}

// SetupWithManager registers the reconciler.
func (r *AgentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1.Agent{}).
		Owns(&appsv1.StatefulSet{}).
		// an agent's clone list is derived from the project's repositories, so a
		// repository appearing or being removed must reconcile every agent in
		// that namespace. Without this the workload keeps cloning a repository
		// that no longer exists, and a session that cannot start is a person who
		// cannot work.
		Watches(&v1.Repository{}, handler.EnqueueRequestsFromMapFunc(r.agentsInNamespace)).
		Complete(r)
}

// agentsInNamespace turns a repository event into a reconcile request for every
// agent in the same project.
func (r *AgentReconciler) agentsInNamespace(ctx context.Context, obj client.Object) []reconcile.Request {
	var agents v1.AgentList
	if err := r.List(ctx, &agents, client.InNamespace(obj.GetNamespace())); err != nil {
		return nil
	}
	reqs := make([]reconcile.Request, 0, len(agents.Items))
	for _, a := range agents.Items {
		reqs = append(reqs, reconcile.Request{
			NamespacedName: types.NamespacedName{Namespace: a.Namespace, Name: a.Name}})
	}
	return reqs
}

func ptr[T any](v T) *T { return &v }

var _ = intstr.FromInt

// ensureSkills merges the agent's capabilities into one ConfigMap of skill
// content and returns its name and a hash over it.
//
// The platform mounts content at a path it defines; the harness entrypoint is
// what makes it discoverable to whatever runs inside. Nothing here names a
// runtime's directory, because pi is one harness among several.
func (r *AgentReconciler) ensureSkills(ctx context.Context, agent *v1.Agent) (string, string, map[string]string, error) {
	if len(agent.Spec.Capabilities) == 0 {
		return "", "", nil, nil
	}
	data := map[string]string{}
	hashes := make([]string, 0, len(agent.Spec.Capabilities))
	for _, name := range agent.Spec.Capabilities {
		var cap v1.AgentCapability
		if err := r.Get(ctx, types.NamespacedName{Namespace: agent.Namespace, Name: name}, &cap); err != nil {
			if apierrors.IsNotFound(err) {
				return "", "", nil, fmt.Errorf("capability %q not found in this namespace", name)
			}
			return "", "", nil, err
		}
		if cap.Status.Phase != v1.PhaseReady || cap.Status.Hash == "" {
			// the skill content is not resolved yet; do not run an agent whose
			// instructions are missing
			return "", "", nil, fmt.Errorf("capability %q is %s: %s", name, cap.Status.Phase, cap.Status.Message)
		}
		hashes = append(hashes, cap.Status.Hash)
		var cm corev1.ConfigMap
		cmName := "factory-skill-" + cap.Name + "-" + cap.Status.Hash
		if err := r.Get(ctx, types.NamespacedName{Namespace: agent.Namespace, Name: cmName}, &cm); err != nil {
			return "", "", nil, fmt.Errorf("skill content for %q: %w", name, err)
		}
		for k, v := range cm.Data {
			// a ConfigMap key allows no slash, so the key is flattened; the volume
			// maps it back to its real path with Items, further down
			data[strings.ReplaceAll(cap.Name+"/"+k, "/", "__")] = v
		}
	}
	sort.Strings(hashes)
	joined := strings.Join(hashes, "-") + fmt.Sprint(len(data))

	merged := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "factory-skills-" + agent.Name, Namespace: agent.Namespace,
		Labels: map[string]string{"factory/agent": agent.Name},
		OwnerReferences: []metav1.OwnerReference{{
			APIVersion: v1.GroupVersion.String(), Kind: "Agent",
			Name: agent.Name, UID: agent.UID}}},
		Data: data}
	var existing corev1.ConfigMap
	err := r.Get(ctx, types.NamespacedName{Namespace: agent.Namespace, Name: merged.Name}, &existing)
	if apierrors.IsNotFound(err) {
		if err := r.Create(ctx, merged); err != nil {
			return "", "", nil, err
		}
	} else if err != nil {
		return "", "", nil, err
	} else if !maps.Equal(existing.Data, merged.Data) {
		existing.Data = merged.Data
		if err := r.Update(ctx, &existing); err != nil {
			return "", "", nil, err
		}
	}
	return joined, merged.Name, data, nil
}

// capabilityGrants turns the agent's capabilities into policy rules. The baseline
// Role is read-only; a capability is how an agent gets more, and the grant lives
// on the instance so one template can run with two different sets of powers.
func (r *AgentReconciler) capabilityGrants(ctx context.Context, agent *v1.Agent) ([]rbacv1.PolicyRule, error) {
	var out []rbacv1.PolicyRule
	for _, name := range agent.Spec.Capabilities {
		var cap v1.AgentCapability
		if err := r.Get(ctx, types.NamespacedName{Namespace: agent.Namespace, Name: name}, &cap); err != nil {
			if apierrors.IsNotFound(err) {
				return nil, fmt.Errorf("capability %q not found in this namespace", name)
			}
			return nil, err
		}
		for _, g := range cap.Spec.Grants {
			rule := rbacv1.PolicyRule{APIGroups: g.APIGroups, Resources: g.Resources, Verbs: g.Verbs}
			// a wildcard is not a capability, it is admin with a smaller name
			if hasWildcard(rule) {
				return nil, fmt.Errorf("capability %q grants a wildcard; enumerate the verbs and resources", name)
			}
			out = append(out, rule)
		}
	}
	return out, nil
}

// hasWildcard reports whether a rule asks for everything.
func hasWildcard(rule rbacv1.PolicyRule) bool {
	for _, list := range [][]string{rule.APIGroups, rule.Resources, rule.Verbs} {
		for _, v := range list {
			if v == "*" {
				return true
			}
		}
	}
	return false
}

// ensureReadAccess gives a chat agent its own identity and a read-only view of
// its namespace, so it can answer "what runs here" without being able to change
// anything and without ever reading a Secret.
//
// Secrets are deliberately absent from the Role. They hold every other agent's
// Matrix token and git key, and a model that can read them is a model that can
// impersonate the platform.
func (r *AgentReconciler) ensureReadAccess(ctx context.Context, agent *v1.Agent) error {
	grants, err := r.capabilityGrants(ctx, agent)
	if err != nil {
		return err
	}
	labels := map[string]string{"factory/agent": agent.Name}
	owner := []metav1.OwnerReference{{
		APIVersion: v1.GroupVersion.String(), Kind: "Agent",
		Name: agent.Name, UID: agent.UID}}

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{
		Name: agent.Name, Namespace: agent.Namespace, Labels: labels, OwnerReferences: owner}}
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: agent.Name, Namespace: agent.Namespace, Labels: labels, OwnerReferences: owner},
		Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Verbs: []string{"get", "list"},
				Resources: []string{"pods", "services", "configmaps", "persistentvolumeclaims", "events", "nodes"}},
			{APIGroups: []string{"apps"}, Verbs: []string{"get", "list"},
				Resources: []string{"deployments", "statefulsets", "replicasets", "daemonsets"}},
			{APIGroups: []string{"batch"}, Verbs: []string{"get", "list"}, Resources: []string{"jobs", "cronjobs"}},
			// the platform's own objects: who belongs to what, and what it is made of
			{APIGroups: []string{v1.GroupVersion.Group}, Verbs: []string{"get", "list"}, Resources: []string{"*"}},
			// usage, not cost: there is no cost data in the cluster to read
			{APIGroups: []string{"metrics.k8s.io"}, Verbs: []string{"get", "list"}, Resources: []string{"pods", "nodes"}},
		}}
	// capability grants are a union on top of the baseline, never a replacement:
	// a capability adds reach, it does not take away the read-only default
	role.Rules = append(role.Rules, grants...)
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: agent.Name, Namespace: agent.Namespace, Labels: labels, OwnerReferences: owner},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: agent.Name},
		Subjects:   []rbacv1.Subject{{Kind: "ServiceAccount", Name: agent.Name, Namespace: agent.Namespace}},
	}
	for _, obj := range []client.Object{sa, role, binding} {
		if err := r.ensureObject(ctx, obj); err != nil {
			return err
		}
	}
	return nil
}

// ensureReadAccess creates or updates an object in place, keeping it owned by the
// agent so it dies with it.
func (r *AgentReconciler) ensureObject(ctx context.Context, obj client.Object) error {
	err := r.Create(ctx, obj)
	if err == nil {
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	// Update needs the live object's resourceVersion; sending the desired object
	// as-is fails with a conflict, so a changed grant never lands. Read, then
	// write the fields we own.
	existing, ok := obj.DeepCopyObject().(client.Object)
	if !ok {
		return fmt.Errorf("cannot copy %T", obj)
	}
	if err := r.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, existing); err != nil {
		return err
	}
	switch want := obj.(type) {
	case *corev1.ServiceAccount:
		// nothing mutable that we own
		return nil
	case *rbacv1.Role:
		existing.(*rbacv1.Role).Rules = want.Rules
	case *rbacv1.RoleBinding:
		existing.(*rbacv1.RoleBinding).RoleRef = want.RoleRef
		existing.(*rbacv1.RoleBinding).Subjects = want.Subjects
	case *corev1.Service:
		existing.(*corev1.Service).Spec.Ports = want.Spec.Ports
		existing.(*corev1.Service).Spec.Selector = want.Spec.Selector
	}
	existing.SetOwnerReferences(obj.GetOwnerReferences())
	existing.SetLabels(obj.GetLabels())
	return r.Update(ctx, existing)
}

// ensureSessionKeys collects the public keys of the project's people into a
// ConfigMap the session's ssh server reads. No keys, no shell: an agent session
// is reachable only by the humans it belongs to.
func (r *AgentReconciler) ensureSessionKeys(ctx context.Context, agent *v1.Agent) error {
	var members v1.MemberList
	if err := r.List(ctx, &members, client.InNamespace(agent.Namespace)); err != nil {
		return err
	}
	var lines []string
	for _, m := range members.Items {
		for _, key := range m.Spec.SSHKeys {
			if k := strings.TrimSpace(key); k != "" {
				lines = append(lines, k)
			}
		}
	}
	sort.Strings(lines)
	keys := strings.Join(lines, "\n")
	if keys != "" {
		keys += "\n"
	}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "session-keys-" + agent.Name, Namespace: agent.Namespace,
			Labels: map[string]string{"factory/agent": agent.Name},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: v1.GroupVersion.String(), Kind: "Agent",
				Name: agent.Name, UID: agent.UID}}},
		Data: map[string]string{"authorized_keys": keys},
	}
	existing := &corev1.ConfigMap{}
	err := r.Get(ctx, types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, cm)
	}
	if err != nil {
		return err
	}
	if existing.Data["authorized_keys"] == keys {
		return nil
	}
	existing.Data["authorized_keys"] = keys
	return r.Update(ctx, existing)
}

// ensureSSHService publishes the session's ssh server on a node port, so a human
// can reach it with a plain `ssh -p <port>`. A ClusterIP would be invisible from
// outside the cluster; this is a deliberate, temporary choice.
func (r *AgentReconciler) ensureSSHService(ctx context.Context, agent *v1.Agent) (int32, error) {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "session-ssh-" + agent.Name, Namespace: agent.Namespace,
			Labels: map[string]string{"factory/agent": agent.Name},
			// an open port must die with the session it serves
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: v1.GroupVersion.String(), Kind: "Agent",
				Name: agent.Name, UID: agent.UID}}},
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeNodePort,
			Selector: map[string]string{"factory/agent": agent.Name},
			Ports: []corev1.ServicePort{{
				Name: "ssh", Port: sessionSSHPort, TargetPort: intstr.FromInt32(sessionSSHPort), Protocol: corev1.ProtocolTCP,
			}},
		},
	}
	existing := &corev1.Service{}
	err := r.Get(ctx, types.NamespacedName{Namespace: svc.Namespace, Name: svc.Name}, existing)
	if apierrors.IsNotFound(err) {
		if err := r.Create(ctx, svc); err != nil {
			return 0, err
		}
		return svc.Spec.Ports[0].NodePort, nil
	}
	if err != nil {
		return 0, err
	}
	// an existing service must be adopted, not only updated: without the owner
	// reference it would outlive the agent and leave a port open for nothing
	changed := false
	if len(existing.OwnerReferences) == 0 {
		existing.OwnerReferences = svc.OwnerReferences
		changed = true
	}
	if len(existing.Spec.Selector) == 0 || existing.Spec.Selector["factory/agent"] != agent.Name {
		existing.Spec.Selector = svc.Spec.Selector
		changed = true
	}
	if !changed {
		return existing.Spec.Ports[0].NodePort, nil
	}
	if err := r.Update(ctx, existing); err != nil {
		return 0, err
	}
	return existing.Spec.Ports[0].NodePort, nil
}
