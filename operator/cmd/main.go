// Command operator runs the chainee factory controllers.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"go.uber.org/zap/zapcore"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	factoryv1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/operator/internal/clients"
	"chainee.org/chainee/operator/internal/controllers"
)

func main() {
	var metricsAddr string
	var logLevel string
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "metrics endpoint")
	flag.StringVar(&logLevel, "log-level", "info", "log level: debug, info, warn or error")
	flag.Parse()

	level, err := zapcore.ParseLevel(logLevel)
	must(err)
	ctrl.SetLogger(zap.New(zap.UseDevMode(true), zap.Level(level)))
	scheme := runtime.NewScheme()
	must(clientgoscheme.AddToScheme(scheme))
	must(appsv1.AddToScheme(scheme))
	must(corev1.AddToScheme(scheme))
	must(factoryv1.AddToScheme(scheme))
	must(gatewayv1.Install(scheme))

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:  scheme,
		Metrics: metricsserver.Options{BindAddress: metricsAddr},
	})
	must(err)

	platform := &clients.Platform{Kube: mgr.GetClient()}
	nodeIP, err := discoverNodeIP()
	must(err)
	if override := os.Getenv("FACTORY_NODE_IP"); override != "" {
		nodeIP = override
	}
	image := os.Getenv("FACTORY_IMAGE")
	dockerHost := os.Getenv("DOCKER_HOST")

	setups := []interface {
		SetupWithManager(ctrl.Manager) error
	}{
		&controllers.ProviderReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()},
		&controllers.ProjectReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform},
		&controllers.MemberReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform},
		&controllers.RepositoryReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform},
		&controllers.AgentReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(),
			Platform: platform, NodeIP: nodeIP, Image: image, DockerHost: dockerHost},
		&controllers.RoomReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform},
		&controllers.BudgetReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform,
			Recorder: mgr.GetEventRecorder("chainee-operator")},
		&controllers.CapabilityReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(),
			Platform: &controllers.AgentReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Platform: platform}},
	}
	for _, s := range setups {
		must(s.SetupWithManager(mgr))
	}
	must(mgr.Start(ctrl.SetupSignalHandler()))
}

// discoverNodeIP returns the first InternalIP of any node, so the operator does
// not need to be told where it runs.
func discoverNodeIP() (string, error) {
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return "", err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return "", err
	}
	nodes, err := cs.CoreV1().Nodes().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return "", err
	}
	for _, n := range nodes.Items {
		for _, a := range n.Status.Addresses {
			if a.Type == corev1.NodeInternalIP && strings.Contains(a.Address, ".") {
				return a.Address, nil
			}
		}
	}
	return "", fmt.Errorf("no node InternalIP found")
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
