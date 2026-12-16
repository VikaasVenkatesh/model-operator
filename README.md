# model-operator

A minimal Kubernetes operator that manages AI model deployments at the edge.
It defines a `ModelDeployment` custom resource and a controller that
reconciles each one into a serving `Deployment` and `Service`, targeted at
lightweight [k3s](https://k3s.io) clusters and installed with a Helm chart.

```
┌─────────────────────┐      watches      ┌──────────────────────┐
│  ModelDeployment CR │ ◄──────────────── │  model-operator      │
│  (modelName, image, │                   │  (controller-runtime │
│   replicas, port)   │ ────────────────► │   reconciler)        │
└─────────────────────┘     reconciles    └──────────┬───────────┘
                                                     │ creates/owns
                                     ┌───────────────┴───────────────┐
                                     ▼                               ▼
                            ┌────────────────┐              ┌────────────────┐
                            │  Deployment    │              │  Service       │
                            │  (model pods)  │              │  (endpoint)    │
                            └────────────────┘              └────────────────┘
```

## What this demonstrates

- **CRD authoring** — a `ModelDeployment` custom resource with OpenAPI
  validation, defaults, a status subresource, printer columns, and a
  short name (`kubectl get mdep`). See
  [`api/v1alpha1/modeldeployment_types.go`](api/v1alpha1/modeldeployment_types.go);
  the CRD YAML is generated from it by controller-gen.
- **Operator/controller pattern** — a level-triggered reconciler built on
  controller-runtime. It watches `ModelDeployment` objects *and* the
  children it owns, so drift (e.g. someone manually scales the
  Deployment) is reverted on the next reconcile. Owner references make
  cleanup automatic on CR deletion. See
  [`internal/controller/modeldeployment_controller.go`](internal/controller/modeldeployment_controller.go).
- **k3s / edge context** — the demo runs on a real k3s cluster; images
  default to `IfNotPresent` (edge sites often preload images rather than
  pull), and both the operator and the workloads carry small resource
  requests suited to constrained nodes.
- **Helm packaging** — the operator installs via a chart in
  [`charts/model-operator`](charts/model-operator), with the CRD in
  `crds/` (installed before templates render), templated RBAC, and
  values for image, resources, and leader election.

## The custom resource

```yaml
apiVersion: ml.example.com/v1alpha1
kind: ModelDeployment
metadata:
  name: sentiment-analyzer
spec:
  modelName: sentiment-analyzer   # exported to pods as MODEL_NAME
  image: toy-model-server:0.1.0   # any HTTP server image works
  replicas: 2                     # defaults to 1
  port: 8080                      # defaults to 8080
  resources:                      # standard corev1 resource requirements
    requests: {cpu: 50m, memory: 32Mi}
```

Status reports `availableReplicas`, a coarse `phase`
(Pending / Progressing / Available), and a `Ready` condition:

```
$ kubectl get mdep
NAME                 MODEL                DESIRED   AVAILABLE   PHASE       AGE
sentiment-analyzer   sentiment-analyzer   2         2           Available   1m
```

### Serving a real model: vLLM

The spec also carries what production inference servers need: container
`args` and `env`, a `readinessProbe` (weights take minutes to load), a
memory-backed `/dev/shm` via `sharedMemorySize`, and `metricsPath`, which adds
Prometheus scrape annotations and reports `status.metricsEndpoint`.
[`examples/vllm-qwen-cpu.yaml`](examples/vllm-qwen-cpu.yaml) runs vLLM's
OpenAI-compatible server on CPU; see [`docs/vllm.md`](docs/vllm.md) for a
walkthrough on a local k3s/k3d cluster.

## Running it locally

Prerequisites: Docker, a k3s cluster, Helm, kubectl. On macOS the easiest
genuine-k3s setup is [colima](https://github.com/abiosoft/colima):

```sh
colima start --kubernetes   # boots a VM running k3s; docker images are shared with it
```

(On Linux, install k3s directly: `curl -sfL https://get.k3s.io | sh -`.
With k3d or plain k3s, load images with `k3d image import` /
`k3s ctr images import` instead of relying on the shared runtime.)

Then:

```sh
# 1. Build the operator image and the toy model-server image
make docker-build

# 2. Install the CRD + operator via Helm
make deploy

# 3. Create a ModelDeployment
kubectl apply -f examples/sentiment-analyzer.yaml

# 4. Watch the operator converge it
kubectl get mdep -w

# 5. Hit the model endpoint
kubectl run curl --rm -it --restart=Never --image=alpine/curl -- \
  curl -s http://sentiment-analyzer
# {"model": "sentiment-analyzer", "pod": "...", "prediction": "cat", "confidence": 0.87}
```

Try the operator's self-healing: `kubectl scale deployment
sentiment-analyzer --replicas=5` and watch it snap back to the declared 2.

## Development

```sh
make generate    # regenerate deepcopy code after editing api/ types
make manifests   # regenerate the CRD into the Helm chart
make test        # vet + unit tests
make build       # build bin/manager
```

The controller can also run outside the cluster against your kubeconfig
during development: `go run ./cmd`.

## Layout

```
api/v1alpha1/          ModelDeployment types (source of truth for the CRD)
internal/controller/   reconciler
cmd/                   manager entrypoint
charts/model-operator/ Helm chart (CRD in crds/, RBAC + operator Deployment in templates/)
hack/model-server/     toy Python "inference" server used by the demo
examples/              sample ModelDeployments (toy server, vLLM on CPU)
docs/                  guides (vLLM)
```
