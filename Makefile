IMG ?= model-operator:0.1.0
MODEL_IMG ?= toy-model-server:0.1.0
CONTROLLER_GEN = go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.19.0

.PHONY: generate manifests build test docker-build deploy undeploy demo

## Regenerate deepcopy code after editing api/ types.
generate:
	$(CONTROLLER_GEN) object paths=./api/...

## Regenerate the CRD (into the Helm chart) and reference RBAC role.
manifests:
	$(CONTROLLER_GEN) crd rbac:roleName=model-operator paths=./... \
		output:crd:artifacts:config=charts/model-operator/crds \
		output:rbac:artifacts:config=config/rbac

build: generate
	go build -o bin/manager ./cmd

test:
	go vet ./...
	go test ./...

docker-build:
	docker build -t $(IMG) .
	docker build -t $(MODEL_IMG) hack/model-server

## Install CRD + operator into the current kube context via Helm.
deploy:
	helm upgrade --install model-operator charts/model-operator \
		--namespace model-operator-system --create-namespace

undeploy:
	helm uninstall model-operator --namespace model-operator-system

## End-to-end local demo against k3s (see README).
demo: docker-build deploy
	kubectl apply -f examples/sentiment-analyzer.yaml
	kubectl get modeldeployments
