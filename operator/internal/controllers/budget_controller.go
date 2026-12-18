package controllers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	corev1event "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/recorder"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
)

// BudgetReconciler turns a declared budget into an enforced one.
//
// The gateway is the enforcer: the budget becomes a token limit for the
// project's caller in the rate-limit server, and the consumption is the tokens
// the gateway counts for that caller. A weekly allowance is expressed as a
// daily bucket of amount/7 — the gateway has no week unit, and a budget that
// can be spent in an hour is not a budget.
type BudgetReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Platform *clients.Platform
	// Metrics is the gateway's metrics endpoint. Empty means the default
	// in-cluster Service.
	Metrics string
	// Recorder emits the Kubernetes events an operator's behaviour is read
	// from: what limit it wrote, what the gateway counted, what it refused.
	Recorder recorder.EventRecorder
}

// event records a Kubernetes event on a budget; a nil recorder in tests is a
// no-op.
func (r *BudgetReconciler) event(b *factoryv1.Budget, kind, reason, note string) {
	if r.Recorder == nil {
		return
	}
	r.Recorder.Eventf(b, nil, kind, reason, reason, note)
}

// Reconcile enforces the budget and records what the gateway counted.
func (r *BudgetReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	var budget factoryv1.Budget
	if err := r.Get(ctx, req.NamespacedName, &budget); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	log.V(1).Info("reconciling budget", "amount", budget.Spec.Amount, "unit", budget.Spec.Unit,
		"consumption", budget.Status.Consumption, "phase", budget.Status.Phase)
	budget.Spec.Owner = budget.Namespace
	periodStart := weekStart(time.Now())
	budget.Status.PeriodStart = periodStart.Format(time.RFC3339)

	// a new week starts a new allowance: consumption resets with the period
	if budget.Status.PeriodStart != "" && budget.Status.PeriodStart != periodStart.Format(time.RFC3339) {
		if was, err := time.Parse(time.RFC3339, budget.Status.PeriodStart); err == nil && was.Before(periodStart) {
			budget.Status.Consumption = 0
		}
	}

	switch {
	case budget.Spec.Amount != nil && *budget.Spec.Amount < 0:
		budget.Status.Phase = factoryv1.PhaseError
		budget.Status.Message = "amount cannot be negative"
		log.Info("budget amount is negative", "amount", *budget.Spec.Amount)
		r.event(&budget, corev1event.EventTypeWarning, "InvalidAmount", budget.Status.Message)
		return ctrl.Result{}, r.Status().Update(ctx, &budget)
	case budget.Spec.Amount == nil:
		// unlimited: nothing to enforce, but consumption is still worth counting
		budget.Status.Phase = factoryv1.PhaseReady
		budget.Status.Message = "unlimited: no amount declared"
	}

	// the project's caller is the bucket the network counts against
	caller := string(readSecretData(ctx, r.Client, budget.Namespace, gatewayCredentialSecret)["client_id"])
	if caller == "" {
		budget.Status.Phase = factoryv1.PhasePending
		budget.Status.Message = "no gateway credential for this project yet"
		log.Info("budget has no gateway credential yet", "namespace", budget.Namespace)
		return ctrl.Result{RequeueAfter: 15 * time.Second}, r.Status().Update(ctx, &budget)
	}
	log.V(1).Info("budget caller", "caller", caller)

	if err := r.ensureLimit(ctx); err != nil {
		budget.Status.Phase = factoryv1.PhaseError
		budget.Status.Message = err.Error()
		log.Error(err, "cannot write the rate-limit configuration")
		r.event(&budget, corev1event.EventTypeWarning, "LimitWriteFailed", err.Error())
		return ctrl.Result{}, r.Status().Update(ctx, &budget)
	}

	// consumption from the gateway's token counters
	total, err := r.scrapeConsumption(caller)
	if err != nil {
		budget.Status.Message = "the gateway is not reachable: " + err.Error()
		log.Error(err, "cannot read the gateway's token counters")
		r.event(&budget, corev1event.EventTypeWarning, "GatewayUnreachable", err.Error())
	} else {
		// the gateway's counter restarts with the process: accumulate the rise,
		// and treat a fall as a fresh counter
		if delta := total - budget.Status.Observed; delta > 0 {
			budget.Status.Consumption += delta
		}
		log.V(1).Info("gateway token counter", "total", total, "observed", budget.Status.Observed,
			"consumption", budget.Status.Consumption)
		budget.Status.Observed = total
	}

	if budget.Spec.Amount != nil {
		limit := *budget.Spec.Amount
		switch {
		case budget.Status.Consumption >= limit:
			budget.Status.Phase = factoryv1.PhaseOver
			budget.Status.Message = fmt.Sprintf("over: %d of %d tokens this week", budget.Status.Consumption, limit)
		default:
			budget.Status.Phase = factoryv1.PhaseReady
			budget.Status.Message = fmt.Sprintf("%d of %d tokens this week", budget.Status.Consumption, limit)
		}
	} else if budget.Status.Phase != factoryv1.PhaseError {
		budget.Status.Message = fmt.Sprintf("unlimited: %d tokens this week", budget.Status.Consumption)
	}

	// the status computed above is the record; an Update of the object (the
	// overrun annotation) returns the server's status and would overwrite it,
	// so keep our own copy until the status subresource is written at the end
	computed := budget.Status.DeepCopy()

	// one line in the room when the budget runs over, once: the status is the
	// record, the message is the courtesy
	if computed.Phase == factoryv1.PhaseOver && budget.Annotations["chainee.org/over-announced"] == "" {
		log.Info("budget is over, announcing it in the project room", "consumption", computed.Consumption)
		if err := r.announceOver(ctx, budget, *computed); err != nil {
			log.Error(err, "cannot announce the overrun in the project room")
			r.event(&budget, corev1event.EventTypeWarning, "AnnounceFailed", err.Error())
		} else {
			updated := budget.DeepCopy()
			if updated.Annotations == nil {
				updated.Annotations = map[string]string{}
			}
			updated.Annotations["chainee.org/over-announced"] = periodStart.Format(time.DateOnly)
			if err := r.Update(ctx, updated); err != nil {
				log.Error(err, "cannot record the overrun announcement")
				return ctrl.Result{}, err
			}
			r.event(updated, corev1event.EventTypeNormal, "OverBudget", computed.Message)
		}
	}
	if computed.Phase != factoryv1.PhaseOver && budget.Annotations["chainee.org/over-announced"] != "" {
		updated := budget.DeepCopy()
		delete(updated.Annotations, "chainee.org/over-announced")
		if err := r.Update(ctx, updated); err != nil {
			log.Error(err, "cannot clear the overrun announcement")
			return ctrl.Result{}, err
		}
	}

	// an annotation Update moved the resourceVersion: write the computed status
	// against the latest object, not the one read at the top of the reconcile
	fresh := factoryv1.Budget{}
	if err := r.Get(ctx, req.NamespacedName, &fresh); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	fresh.Status = *computed
	if err := r.Status().Update(ctx, &fresh); err != nil {
		log.Error(err, "cannot write the budget status", "phase", fresh.Status.Phase, "message", fresh.Status.Message)
		return ctrl.Result{}, err
	}
	log.V(1).Info("budget status written", "phase", fresh.Status.Phase, "message", fresh.Status.Message)
	return ctrl.Result{RequeueAfter: 60 * time.Second}, nil
}

// dailyLimit is the weekly amount spread over the seven days the gateway can
// express. Nil means unlimited; a positive weekly amount always leaves at
// least one token a day.
func dailyLimit(weekly *int64) int64 {
	if weekly == nil {
		return 0
	}
	d := *weekly / 7
	if d < 1 && *weekly > 0 {
		d = 1
	}
	return d
}

// ensureLimit writes the per-caller daily token limits into the rate-limit
// server's configuration. The whole configuration is rebuilt from the Budgets
// that exist, so the strictest budget a project declares is the one enforced
// and a removed project leaves no stale entry.
func (r *BudgetReconciler) ensureLimit(ctx context.Context) error {
	var budgets factoryv1.BudgetList
	if err := r.List(ctx, &budgets); err != nil {
		return err
	}
	// the strictest declared token budget per caller wins: two budgets that
	// disagree are two declarations, and the smaller allowance is the promise
	limits := map[string]int64{}
	for i := range budgets.Items {
		b := &budgets.Items[i]
		if b.Spec.Amount == nil {
			continue
		}
		if b.Spec.Unit != "" && b.Spec.Unit != "tokens" {
			continue
		}
		caller := string(readSecretData(ctx, r.Client, b.Namespace, gatewayCredentialSecret)["client_id"])
		if caller == "" {
			continue
		}
		daily := dailyLimit(b.Spec.Amount)
		if cur, ok := limits[caller]; !ok || daily < cur {
			limits[caller] = daily
		}
	}
	name := rateLimitConfig()
	var cm corev1.ConfigMap
	if err := r.Get(ctx, types.NamespacedName{Namespace: rateLimitNamespace(), Name: name}, &cm); err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("rate-limit server is not installed (no %s/%s)", rateLimitNamespace(), name)
		}
		return err
	}
	want := renderLimitConfig(limits)
	if cm.Data["config.yaml"] == want {
		return nil
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data["config.yaml"] = want
	if err := r.Update(ctx, &cm); err != nil {
		return err
	}
	// the server mounts the file with subPath, which never sees an update:
	// a new config is a new process
	if err := r.restartRateLimit(ctx, want); err != nil {
		return err
	}
	log.FromContext(ctx).Info("rate-limit configuration written", "limits", limits, "namespace", rateLimitNamespace())
	return nil
}

// restartRateLimit rolls the rate-limit server when its configuration changed.
// The checksum of the configuration is the annotation, so a converged cluster
// is not rolled again on every reconcile.
func (r *BudgetReconciler) restartRateLimit(ctx context.Context, config string) error {
	sum := sha256.Sum256([]byte(config))
	want := hex.EncodeToString(sum[:])[:16]
	var dep appsv1.Deployment
	if err := r.Get(ctx, types.NamespacedName{Namespace: rateLimitNamespace(), Name: "ratelimit"}, &dep); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	if dep.Spec.Template.Annotations["chainee.org/limit-config"] == want {
		return nil
	}
	if dep.Spec.Template.Annotations == nil {
		dep.Spec.Template.Annotations = map[string]string{}
	}
	dep.Spec.Template.Annotations["chainee.org/limit-config"] = want
	if err := r.Update(ctx, &dep); err != nil {
		return err
	}
	log.FromContext(ctx).Info("rate-limit server rolled to a new configuration", "checksum", want)
	return nil
}

// announceOver says it once in the project's general room.
func (r *BudgetReconciler) announceOver(ctx context.Context, budget factoryv1.Budget, status factoryv1.BudgetStatus) error {
	var rooms factoryv1.RoomList
	if err := r.List(ctx, &rooms, client.InNamespace(budget.Namespace)); err != nil {
		return err
	}
	var roomID string
	for i := range rooms.Items {
		if rooms.Items[i].Spec.Scope == "project" {
			roomID = rooms.Items[i].Status.RoomID
			break
		}
	}
	if roomID == "" {
		return fmt.Errorf("no project room")
	}
	msg, err := r.Platform.Messaging(ctx)
	if err != nil {
		return err
	}
	limit := int64(0)
	if budget.Spec.Amount != nil {
		limit = *budget.Spec.Amount
	}
	return msg.SendMessage(roomID, fmt.Sprintf(
		"Budget stop: %s has spent %d of its %d tokens this week. The gateway now refuses its model calls until the allowance is raised or the week turns.",
		budget.Namespace, status.Consumption, limit))
}

// consumptionLine matches one token counter series with a chainee_project label.
var consumptionLine = regexp.MustCompile(`^agentgateway_gen_ai_client_token_usage_sum\{([^}]*)\} ([0-9.eE+-]+)$`)

// scrapeConsumption reads the gateway's token counters for one project: the
// input and output token sums, which is what a budget is counted in. The cached
// token types are excluded: the input series already includes them.
func (r *BudgetReconciler) scrapeConsumption(project string) (int64, error) {
	metrics := r.Metrics
	if metrics == "" {
		metrics = gatewayMetricsURL()
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get(metrics)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("metrics: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	return consumptionFor(string(body), project), nil
}

// consumptionFor sums one project's input and output token counters in a
// Prometheus text exposition. The cached token types are excluded: the input
// series already includes them, so adding them would count twice.
func consumptionFor(exposition, project string) int64 {
	var total int64
	for _, line := range strings.Split(exposition, "\n") {
		m := consumptionLine.FindStringSubmatch(line)
		if m == nil || !strings.Contains(m[1], `chainee_project="`+project+`"`) {
			continue
		}
		// input and output only: input_cache_read / input_cache_write are
		// already part of input and would count twice
		if !strings.Contains(m[1], `gen_ai_token_type="input"`) && !strings.Contains(m[1], `gen_ai_token_type="output"`) {
			continue
		}
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		total += int64(v)
	}
	return total
}

// rateLimitConfig is the rate-limit server's ConfigMap, and the namespace it
// lives in. Both are the brick's, installed by its manifest.
func rateLimitConfig() string {
	if v := os.Getenv("FACTORY_RATELIMIT_CONFIG"); v != "" {
		return v
	}
	return "ratelimit-config"
}

func rateLimitNamespace() string {
	if v := os.Getenv("FACTORY_RATELIMIT_NAMESPACE"); v != "" {
		return v
	}
	return "ratelimit"
}

// gatewayMetricsURL is the gateway's metrics endpoint, in-cluster.
func gatewayMetricsURL() string {
	if v := os.Getenv("FACTORY_GATEWAY_METRICS_URL"); v != "" {
		return v
	}
	return "http://chainee-gateway-metrics." + gatewayNamespace() + ".svc.cluster.local:15020/metrics"
}

// parseLimitConfig reads the per-caller daily token limits out of the server's
// configuration: one descriptor entry keyed by x-chainee-project, matched to a
// caller's client id.
var limitBlock = regexp.MustCompile(`(?m)^  - key: x-chainee-project\n(?:    value: "([^"]+)"\n)?    rate_limit:\n      unit: day\n      requests_per_unit: ([0-9]+)\n`)

func parseLimitConfig(cfg string) map[string]int64 {
	out := map[string]int64{}
	for _, m := range limitBlock.FindAllStringSubmatch(cfg, -1) {
		if m[1] == "" {
			continue
		}
		if v, err := strconv.ParseInt(m[2], 10, 64); err == nil {
			out[m[1]] = v
		}
	}
	return out
}

// unlimitedDaily is the daily ceiling a caller without a declared budget gets:
// large enough that no real project reaches it, finite because the rate-limit
// server has no "no limit" descriptor and a missing entry would refuse.
const unlimitedDaily = 1_000_000_000

// renderLimitConfig writes the descriptors back: a catch-all for callers that
// declare no budget, then one per caller in a stable order.
func renderLimitConfig(entries map[string]int64) string {
	var b strings.Builder
	b.WriteString("domain: agentgateway\ndescriptors:\n")
	fmt.Fprintf(&b, "  - key: x-chainee-project\n    rate_limit:\n      unit: day\n      requests_per_unit: %d\n", unlimitedDaily)
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "  - key: x-chainee-project\n    value: %q\n    rate_limit:\n      unit: day\n      requests_per_unit: %d\n", k, entries[k])
	}
	return b.String()
}

// weekStart is the most recent Monday at midnight, UTC. Weeks start on Monday
// because the people using this do; the boundary is a choice and it is made once,
// here.
func weekStart(t time.Time) time.Time {
	t = t.UTC()
	day := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -day)
}

// SetupWithManager registers the reconciler.
func (r *BudgetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1.Budget{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Complete(r)
}
