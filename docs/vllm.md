# Serving vLLM with model-operator

`examples/vllm-qwen-cpu.yaml` runs vLLM's OpenAI-compatible server on CPU
(no GPU needed) as a `ModelDeployment`. It uses the spec fields added for
real inference servers:

| Field | Why vLLM needs it |
|---|---|
| `args` | vLLM is configured through `vllm serve` flags (model id, max model length, batch limits). |
| `env` | Engine knobs such as `VLLM_CPU_KVCACHE_SPACE` (CPU KV cache size in GiB). |
| `readinessProbe` | Loading weights and warming up takes minutes. Without a probe the pod looks ready immediately and the Service sends traffic to a server that cannot answer. |
| `sharedMemorySize` | Mounts a memory-backed `/dev/shm`; the 64Mi container default is too small for PyTorch workers. |
| `metricsPath` | vLLM exposes Prometheus metrics on its API port. Sets `prometheus.io/*` pod annotations and reports `status.metricsEndpoint`. |

## Run it on a local cluster

Any k3s works. Two easy options on a laptop:

```sh
# macOS: colima runs real k3s and shares Docker's image store with it
colima start --cpu 8 --memory 10 --kubernetes

# or k3d (k3s in Docker), on macOS or Linux
k3d cluster create vllm --agents 0
```

Build the operator, install the CRD and operator, then create the model:

```sh
make docker-build
# with k3d, import the image: k3d image import model-operator:0.2.0 -c vllm
make deploy
kubectl apply -f charts/model-operator/crds/   # Helm does not upgrade CRDs on `helm upgrade`
kubectl apply -f examples/vllm-qwen-cpu.yaml
kubectl get mdep qwen-cpu -w
```

```
NAME       MODEL                   DESIRED   AVAILABLE   PHASE       AGE
qwen-cpu   qwen2.5-0.5b-instruct   1         1           Available   2m
```

Talk to it through the Service (port 80 maps to the container's 8000):

```sh
kubectl run curl --rm -it --restart=Never --image=alpine/curl -- \
  curl -s http://qwen-cpu/v1/completions -H 'content-type: application/json' \
  -d '{"model":"qwen2.5-0.5b-instruct","prompt":"Kubernetes is","max_tokens":20}'

kubectl get mdep qwen-cpu -o jsonpath='{.status.metricsEndpoint}'
# http://qwen-cpu.default.svc:80/metrics
```

[vLLM Console](https://github.com/VikaasVenkatesh/vllm-console) can create
these `ModelDeployment`s for you and chart their metrics (its Kubernetes
backend).
