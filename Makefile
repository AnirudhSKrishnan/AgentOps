BINARY      := gateway
IMAGE       := ghcr.io/anirudhskrishnan/agentops
TAG         := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
NAMESPACE   := agentops
TF_DIR      := terraform

.PHONY: build run test lint docker-build docker-push deploy rollback monitoring terraform-init terraform-fmt terraform-validate terraform-plan terraform-apply clean

build:
	go build -o bin/$(BINARY) ./cmd/gateway

run:
	POLICY_FILE=configs/policy.yaml go run ./cmd/gateway

test:
	go test -race ./...

lint:
	go vet ./...
	test -z "$$(gofmt -l .)"

docker-build:
	docker build -t $(IMAGE):$(TAG) .

docker-push: docker-build
	docker push $(IMAGE):$(TAG)

# applies all k8s manifests in the k8s/gateway/ directory
deploy:
	kubectl apply -f k8s/namespace.yaml
	kubectl apply -f k8s/rbac/
	kubectl apply -f k8s/gateway/
	kubectl rollout status deployment/agentops -n $(NAMESPACE)

# rolls back the gateway deployment one revision
rollback:
	kubectl rollout undo deployment/agentops -n $(NAMESPACE)

# install monitoring stack (OTel collector + Grafana)
monitoring:
	kubectl apply -f k8s/monitoring/namespace.yaml
	kubectl apply -f k8s/monitoring/

terraform-init:
	terraform -chdir=$(TF_DIR) init

terraform-fmt:
	terraform -chdir=$(TF_DIR) fmt -recursive

terraform-validate: terraform-init
	terraform -chdir=$(TF_DIR) validate

terraform-plan: terraform-init
	terraform -chdir=$(TF_DIR) plan

terraform-apply: terraform-init
	terraform -chdir=$(TF_DIR) apply

clean:
	rm -rf bin/
