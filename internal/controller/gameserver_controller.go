/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	gamev1alpha1 "github.com/EthanMCao/respawn/api/v1alpha1"
)

const (
	// gameServerNodePort is the fixed NodePort the Service exposes. It MUST match
	// the host->NodePort mapping in hack/kind-config.yaml (host 25565 -> 30565) so
	// a Minecraft client on the dev machine can reach the Pod. Single-server scope
	// for now; per-server NodePort allocation is future work.
	gameServerNodePort int32 = 30565

	// hostConnectPort is the port on the dev machine that kind forwards to the
	// NodePort above. The player connects their client to localhost:<hostConnectPort>.
	hostConnectPort int32 = 25565

	// externalHost is where players reach the server from. On kind that's the
	// loopback host that kind's port-mapping lands on. Phase 8 (GKE) replaces this
	// with a real external/LoadBalancer address.
	externalHost = "localhost"

	// gameServerLabel marks Pods/Services as belonging to a specific GameServer.
	gameServerLabel = "respawn.gg/gameserver"
)

// GameServerReconciler reconciles a GameServer object
type GameServerReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// The controller owns GameServers (+status), and creates/owns Pods and Services,
// so it needs permissions on all three. These markers generate config/rbac/role.yaml.
// +kubebuilder:rbac:groups=game.respawn.gg,resources=gameservers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=game.respawn.gg,resources=gameservers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=game.respawn.gg,resources=gameservers/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete

// Reconcile drives a GameServer toward its desired state. It is level-triggered
// and idempotent: every call re-reads reality and closes whatever gap it finds.
func (r *GameServerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	// 1. READ DESIRED STATE. NotFound => the GameServer was deleted; its Pod and
	// Service are cleaned up by garbage collection (owner references), so we're done.
	var gs gamev1alpha1.GameServer
	if err := r.Get(ctx, req.NamespacedName, &gs); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// 2. ENSURE THE POD (idempotent, owner-referenced). Returns the live Pod.
	pod, err := r.reconcilePod(ctx, &gs)
	if err != nil {
		return ctrl.Result{}, err
	}

	// 3. ENSURE THE SERVICE (idempotent, owner-referenced). This is the stable
	// network endpoint in front of the Pod.
	if err := r.reconcileService(ctx, &gs); err != nil {
		return ctrl.Result{}, err
	}

	// 4. REPORT STATUS, GATING THE ADDRESS ON READINESS. We only advertise an
	// address (and flip to Ready) once the Pod's readiness probe says Minecraft is
	// actually accepting connections — never before.
	ready := isPodReady(pod)
	phase, address := observedStatus(pod, ready)
	if err := r.setStatus(ctx, &gs, phase, address); err != nil {
		return ctrl.Result{}, err
	}

	// 5. WAIT FOR READINESS VIA REQUEUE. If the server isn't accepting connections
	// yet, ask to be reconciled again shortly. The Owns() Pod watch will also wake
	// us when the Pod's readiness flips, but an explicit RequeueAfter is the general
	// tool for "keep checking until a condition holds" (we lean on it hard in Phase 5).
	if !ready && phase != gamev1alpha1.GameServerTerminated {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}
	return ctrl.Result{}, nil
}

// reconcilePod get-or-creates the single game-server Pod and returns the live one.
func (r *GameServerReconciler) reconcilePod(ctx context.Context, gs *gamev1alpha1.GameServer) (*corev1.Pod, error) {
	log := logf.FromContext(ctx)
	desired := r.podForGameServer(gs)
	if err := controllerutil.SetControllerReference(gs, desired, r.Scheme); err != nil {
		return nil, err
	}

	var pod corev1.Pod
	err := r.Get(ctx, client.ObjectKeyFromObject(desired), &pod)
	switch {
	case apierrors.IsNotFound(err):
		log.Info("Creating game server Pod", "pod", desired.Name)
		if err := r.Create(ctx, desired); err != nil {
			return nil, err
		}
		return desired, nil // just created; status is empty (treated as not ready)
	case err != nil:
		return nil, err
	}
	return &pod, nil
}

// reconcileService get-or-creates the NodePort Service in front of the Pod.
func (r *GameServerReconciler) reconcileService(ctx context.Context, gs *gamev1alpha1.GameServer) error {
	log := logf.FromContext(ctx)
	desired := r.serviceForGameServer(gs)
	if err := controllerutil.SetControllerReference(gs, desired, r.Scheme); err != nil {
		return err
	}

	var svc corev1.Service
	err := r.Get(ctx, client.ObjectKeyFromObject(desired), &svc)
	switch {
	case apierrors.IsNotFound(err):
		log.Info("Creating game server Service", "service", desired.Name, "nodePort", gameServerNodePort)
		return r.Create(ctx, desired)
	case err != nil:
		return err
	}
	return nil // already exists; idempotent no-op
}

// podForGameServer builds the desired Pod: ONE bare Pod running the Minecraft
// image, with the spec wired in and a readiness probe that only passes once the
// server is genuinely answering Minecraft status pings.
func (r *GameServerReconciler) podForGameServer(gs *gamev1alpha1.GameServer) *corev1.Pod {
	port := gs.Spec.Port
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      gs.Name, // deterministic name == idempotency key
			Namespace: gs.Namespace,
			Labels:    labelsForGameServer(gs.Name),
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{
				Name:  "minecraft",
				Image: gs.Spec.Image,
				Env: []corev1.EnvVar{
					{Name: "EULA", Value: "TRUE"},                              // itzg won't boot without it
					{Name: "VERSION", Value: gs.Spec.Version},                  // desired Minecraft version
					{Name: "SERVER_PORT", Value: strconv.Itoa(int(port))},      // make the server actually bind spec.Port
				},
				Ports: []corev1.ContainerPort{{
					Name:          "minecraft",
					ContainerPort: port,
					Protocol:      corev1.ProtocolTCP,
				}},
				Resources: gs.Spec.Resources,
				// READINESS: mc-monitor performs a real Minecraft Server List Ping.
				// It succeeds only once the server is up and answering players — the
				// correct definition of "the address is usable." (Same protocol we'll
				// reuse in Phase 5 to read the live player count.)
				ReadinessProbe: &corev1.Probe{
					ProbeHandler: corev1.ProbeHandler{
						Exec: &corev1.ExecAction{
							Command: []string{"mc-monitor", "status", "--host", "localhost", "--port", strconv.Itoa(int(port))},
						},
					},
					InitialDelaySeconds: 15, // don't bother probing before the JVM starts
					PeriodSeconds:       10,
					TimeoutSeconds:      5,
					FailureThreshold:    3,
				},
			}},
		},
	}
}

// serviceForGameServer builds the NodePort Service that fronts the Pod.
func (r *GameServerReconciler) serviceForGameServer(gs *gamev1alpha1.GameServer) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      gs.Name,
			Namespace: gs.Namespace,
			Labels:    labelsForGameServer(gs.Name),
		},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceTypeNodePort,
			// Select THIS GameServer's Pod. The Service only sends traffic to Pods
			// that are Ready (readiness gates Service endpoints), so players are
			// never routed to a server that's still booting.
			Selector: map[string]string{gameServerLabel: gs.Name},
			Ports: []corev1.ServicePort{{
				Name:       "minecraft",
				Protocol:   corev1.ProtocolTCP,
				Port:       gs.Spec.Port,
				TargetPort: intstr.FromString("minecraft"), // the named container port
				NodePort:   gameServerNodePort,
			}},
		},
	}
}

func labelsForGameServer(name string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "respawn",
		"app.kubernetes.io/managed-by": "respawn-controller",
		gameServerLabel:                name,
	}
}

// isPodReady reports whether the Pod's readiness condition is True — i.e. the
// readiness probe is passing and the Pod is in the Service's endpoints.
func isPodReady(pod *corev1.Pod) bool {
	if pod.Status.Phase != corev1.PodRunning {
		return false
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// observedStatus maps observed Pod state to (phase, address). The address is
// populated ONLY when ready — that's the gate.
func observedStatus(pod *corev1.Pod, ready bool) (gamev1alpha1.GameServerPhase, string) {
	switch {
	case ready:
		return gamev1alpha1.GameServerReady, connectAddress()
	case pod.Status.Phase == corev1.PodRunning:
		return gamev1alpha1.GameServerRunning, "" // up, but not yet accepting players
	case pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed:
		return gamev1alpha1.GameServerTerminated, ""
	default:
		return gamev1alpha1.GameServerCreating, ""
	}
}

// connectAddress is the host:port a player points their Minecraft client at.
func connectAddress() string {
	return fmt.Sprintf("%s:%d", externalHost, hostConnectPort)
}

// setStatus writes status.phase and status.address together, only when something
// changed, via the /status subresource.
func (r *GameServerReconciler) setStatus(ctx context.Context, gs *gamev1alpha1.GameServer, phase gamev1alpha1.GameServerPhase, address string) error {
	if gs.Status.Phase == phase && gs.Status.Address == address {
		return nil
	}
	gs.Status.Phase = phase
	gs.Status.Address = address
	return r.Status().Update(ctx, gs)
}

// SetupWithManager registers the controller and the resources it watches: the
// primary GameServer (For), plus the Pods and Services it owns (Owns) so changes
// to either wake a reconcile of the owning GameServer.
func (r *GameServerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&gamev1alpha1.GameServer{}).
		Owns(&corev1.Pod{}).
		Owns(&corev1.Service{}).
		Named("gameserver").
		Complete(r)
}
