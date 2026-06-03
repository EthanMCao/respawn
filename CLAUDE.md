# CLAUDE.md — respawn

> **respawn** is an **on-demand game server platform for Kubernetes.** A user asks
> for a game server (starting with **Minecraft**); a custom `GameServer` resource
> (**CRD**) plus a **Go controller built with Kubebuilder** spins one up on demand,
> hands back a connection address, and shuts it down when nobody's playing.
> Modeled on the open-source project **Agones**. The **custom operator — CRD +
> controller — is the heart of the project** and the core skill being demonstrated.
> Built to learn Kubernetes operators deeply enough to **defend every piece in an
> internship interview.**

---

## How to use this file
- **Read "Current status" first, every session.** It says exactly where we are and what comes next.
- After finishing a phase, **update the status checklist and add to the Decision log.** This file is the single source of truth so we never get lost.
- The Decision log is the *why* behind every choice — it is also Ethan's interview-prep cheat sheet.

---

## Working agreement
- This is a **portfolio project to prep for a Kubernetes internship.** Ethan must understand every part well enough to defend it in interviews.
- Claude acts as a **pair programmer and tutor, not autopilot.**
- **Explain every design decision in plain language, and say *why*.**
- **Build in phases. Pause at the end of each** so Ethan can run it, break it, and ask questions before continuing. **Never build everything at once.**

---

## Current status — READ THIS FIRST

**Active phase → Phase 3 (Expose a connection address) — implemented & verified locally; awaiting your Minecraft client connect, then Phase 4.**

- [x] Repo initialized (`main`, remote → `origin/github.com/EthanMCao/respawn.git`)
- [x] Scope decided: on-demand game server operator (see Decision log)
- [x] Phase 0 — Cluster + operator toolchain (kind `respawn` up · kind 0.31 · kubebuilder 4.14 · Go 1.26.3 · host ports 25565-7 mapped)
- [x] Phase 1 — Scaffold project + design the `GameServer` CRD (CRD installed; Spec/Status designed)
- [x] Phase 2 — Reconciler: spin up the game-server Pod (get-or-create · owner refs · Owns(Pod) · status.phase)
- [~] **Phase 3 — Expose a connection address (NodePort 30565 · readiness gate · address on Ready)  ← WE ARE HERE: built & verified; connect to confirm**
- [ ] Phase 4 — Lifecycle state machine + health
- [ ] Phase 5 — Scale-to-zero when idle
- [ ] Phase 6 — *(optional)* Fleets / warm pool
- [ ] Phase 7 — *(optional)* Observability + polish
- [ ] Phase 8 — Capstone: deploy operator to GKE

**Immediate next step:** with `make run` active, apply creeper, wait for `phase=Ready` + `address=localhost:25565`, connect a Minecraft client and join. Then Phase 4 (lifecycle state machine + liveness/health).

---

## Roadmap

Each phase has a **Goal**, the **Concepts** it teaches (interview territory), and a **Done when** bar. We pause after each.

### Phase 0 — Cluster + operator toolchain
- **Goal:** Docker running, `kind` + `kubebuilder` installed, the `respawn` kind cluster up (with a NodePort port-mapping so we can reach game servers later).
- **Concepts:** what an *operator* is (CRD + controller extending the K8s API), kind as real K8s-in-Docker, the controller-runtime/Kubebuilder toolchain, Agones' architecture at a high level.
- **Done when:** `kubectl get nodes` Ready on `kind-respawn`, and `kubebuilder version` works.

### Phase 1 — Scaffold project + design the `GameServer` CRD
- **Goal:** `kubebuilder init` + `create api` for `game.respawn.gg/v1alpha1`, kind `GameServer`. Design `GameServerSpec` (game, image, version, resources, ports, idleTimeout) and `GameServerStatus` (phase, address, players, lastActiveTime). Install the CRD; apply a sample CR (no controller logic yet).
- **Concepts:** CRDs, API groups/versions, OpenAPI validation, generated DeepCopy code, the **status subresource**, `v1alpha1` versioning.
- **Done when:** `kubectl get gameservers` works and a sample `GameServer` applies cleanly (empty status).

### Phase 2 — Reconciler: spin up the game-server Pod
- **Goal:** implement `Reconcile`: for a `GameServer`, create **one Pod** running the Minecraft image, set an **OwnerReference**, watch owned Pods, write `status.phase`.
- **Concepts:** the controller-runtime manager + reconciler, **level-based reconciliation** (desired vs actual), idempotent create-or-update, **OwnerReferences & garbage collection**, `Owns()` watches, RBAC markers.
- **Done when:** applying a `GameServer` creates a Minecraft Pod; deleting the CR cascades to delete the Pod.

### Phase 3 — Expose a connection address
- **Goal:** create a NodePort Service for the Pod; surface the reachable `IP:port` in `status.address`, gated on readiness.
- **Concepts:** Services / NodePort vs hostPort and **why game servers avoid L7 ingress**, status as the user-facing contract, readiness gating.
- **Done when:** `kubectl get gameserver` shows an address and a Minecraft client (or `mcstatus`) can connect.

### Phase 4 — Lifecycle state machine + health
- **Goal:** drive `GameServer` through Pending → Creating → Running → Ready → Idle → ShuttingDown → Terminated (Agones-style). Detect a dead/unhealthy server and recreate per policy.
- **Concepts:** state machines in controllers, **status conditions**, health/heartbeat (the Agones SDK analogy, done externally), edge vs level triggering.
- **Done when:** the resource visibly moves through states; killing the Pod recreates it (or is marked unhealthy) per policy.

### Phase 5 — Scale-to-zero when idle (the on-demand payoff)
- **Goal:** read live player count (**Minecraft Server List Ping**); when zero for `idleTimeout`, transition to ShuttingDown and tear the Pod down; activity resets the timer.
- **Concepts:** querying external state from a controller, **`RequeueAfter` / periodic reconcile**, **finalizers** for graceful shutdown, the scale-to-zero cost story.
- **Done when:** an empty server auto-shuts-down after the timeout; activity keeps it alive.

### Phase 6 — *(optional)* Fleets / warm pool
- **Goal:** a `Fleet`/`GameServerSet`-style CRD keeping N Ready servers warm for instant allocation, plus a simple allocation path.
- **Concepts:** higher-order controllers (a controller managing other custom resources), allocation, warm pool vs cold start.
- **Done when:** a Fleet maintains N Ready servers and allocation hands one out.

### Phase 7 — *(optional)* Observability + polish
- **Goal:** controller-runtime Prometheus metrics, Kubernetes Events on transitions, optional tiny "request a server" CLI/UI.
- **Concepts:** operator metrics, Events, operability.
- **Done when:** metrics + events tell the lifecycle story.

### Phase 8 — Capstone: deploy operator to GKE
- **Goal:** build/push the operator image, deploy to GKE, run a Minecraft server reachable over the internet, idle-shutdown working in the cloud.
- **Concepts:** shipping an operator (manager Deployment + RBAC), image architecture (arm64 dev → amd64/multi-arch), cloud networking for game servers, cost teardown.
- **Done when:** someone connects to your Minecraft server on GKE; idle shutdown works; then tear down to avoid cost.

---

## Environment & prerequisites
- **Platform:** macOS, Apple Silicon (**arm64**). Matters at the capstone (image architecture).
- **Installed:** docker 29.3 · kubectl 1.34 · go 1.21 · python3 3.12 · node 24.
- **Needed:** `kind` (Phase 0) · `kubebuilder` + `controller-gen` (Phase 0/1) · `helm` only if used later. *(Go may need a bump for current controller-runtime — confirm in Phase 0.)*
- **Local cluster:** kind (Kubernetes-in-Docker), named `respawn`. **Cloud:** GKE (capstone only).
- **Game image:** `itzg/minecraft-server`.

---

## Repo conventions
- `respawn/` is its **own git repo**, separate from the surrounding `~/Documents` folder.
- **Do not commit or push unless Ethan asks.**
- **Commits:** clean and conventional (`feat:`, `fix:`, `docs:`, `chore:`), **no AI-attribution trailers** — this is Ethan's portfolio and the work should read as his. *(Veto-able.)*
- **Layout** (mostly generated by Kubebuilder once we scaffold in Phase 1):
  - `cmd/main.go` — operator (manager) entrypoint
  - `api/v1alpha1/` — `GameServer` types (spec/status) + generated DeepCopy
  - `internal/controller/` — the `GameServer` reconciler
  - `config/` — kustomize manifests (crd/, rbac/, manager/, samples/, default/)
  - `hack/` — dev helpers (e.g. `kind-config.yaml`)
  - `docs/` — notes, diagrams, interview talking points
  - `Makefile`, `Dockerfile`, `PROJECT`, `go.mod` — Kubebuilder-generated

---

## Decision log (the *why*, for interviews)
- **Concept = on-demand game server operator.** "I wrote a Kubernetes operator" is a far sharper signal for an infra/K8s internship than a generic app deploy. The operator (CRD + controller) is the demonstrable skill.
- **Modeled on Agones.** Agones is the production reference for game servers on K8s. We build a *simplified* operator capturing its core ideas (GameServer-wraps-a-Pod, lifecycle state machine, health, on-demand teardown) without re-implementing the whole thing.
- **Kubebuilder + controller-runtime.** The canonical, idiomatic-Go way to build operators; same foundation real projects (incl. Agones-adjacent ones) use.
- **One bare Pod per `GameServer`, not a Deployment.** Game servers are stateful and session-bound; player state lives in that single process. ReplicaSet/Deployment "fungible replica" semantics are wrong here. Agones wraps a bare Pod too. We use OwnerReferences for garbage collection.
- **External observation, not the Agones SDK sidecar.** Agones needs the game *binary* to call its SDK (`Ready`/`Health`/`Shutdown`). We run an **unmodified** Minecraft image, so the controller observes from outside: readiness probe for "up," Minecraft Server List Ping for player count. Honest, defensible divergence from Agones.
- **Networking: NodePort + kind port-mapping locally; revisit on GKE.** Game traffic is raw, latency-sensitive, session-pinned — it doesn't belong behind L7 ingress. Agones uses host ports; we map a NodePort through kind so a local client can connect.
- **`v1alpha1` API version.** Signals an evolving API honestly; lets us change the schema freely while learning.
- **kind for dev / GKE capstone.** Free, fast, offline iteration locally; one real cloud deploy at the end for the cloud talking points without ongoing cost.
- **Owner-reference GC, not manual delete (Phase 2).** The GameServer owns its Pod and Service; deleting the CR lets Kubernetes garbage-collect them. Robust even if the controller is offline; no delete logic/finalizers needed yet.
- **Deterministic names = idempotency (Phase 2).** Pod/Service are named after the GameServer, so get-or-create finds them every time. A random name would create duplicates on every reconcile.
- **`Owns(Pod)` + `Owns(Service)` (Phase 2/3).** Child changes re-trigger reconcile of the owner — needed for live status tracking and Pod self-healing.
- **Status via the /status subresource + skip-if-unchanged guard (Phase 2).** Status writes don't bump `metadata.generation`, and the guard prevents reconcile loops.
- **NodePort 30565, pinned to the kind mapping (Phase 3).** Game traffic is raw TCP, latency-sensitive, session-pinned — not L7 ingress. NodePort 30565 matches host 25565 in hack/kind-config.yaml; `SERVER_PORT` wires spec.Port through so the server binds it.
- **Readiness via `mc-monitor` SLP, gating the address (Phase 3).** Address is advertised and phase flips to Ready only once a real Minecraft Server List Ping answers; readiness also keeps a half-booted Pod out of the Service endpoints. Same SLP reused for player count in Phase 5.
- **Requeue-until-ready (Phase 3).** `RequeueAfter` re-checks readiness — the general tool for polling a condition (heavily used in Phase 5).
- *(append new decisions here as we make them)*

---

## Commands cheat-sheet (grows per phase)
- Create cluster: `kind create cluster --name respawn --config hack/kind-config.yaml` *(Phase 0)*
- Scaffold operator: `kubebuilder init --domain respawn.gg --repo github.com/EthanMCao/respawn` *(Phase 1)*
- Add the API+controller: `kubebuilder create api --group game --version v1alpha1 --kind GameServer --resource --controller` *(Phase 1)*
- Regenerate code/manifests: `make generate && make manifests` *(Phase 1+)*
- Install CRDs into cluster: `make install` *(Phase 1+)*
- Run controller locally (against the cluster): `make run` *(Phase 2+)*
- Watch resources: `kubectl get gameservers,pods -w`
- Current context: `kubectl config current-context`
