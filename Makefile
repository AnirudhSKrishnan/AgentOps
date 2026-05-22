BINARY      := gateway
IMAGE       := ghcr.io/anirudh/k8s-ai-gateway
TAG         := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
NAMESPACE   := ai-gateway

.PHONY: build run test lint docker-build docker-push deploy rollback clean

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
	kubectl apply -f k8s/rbac/
	kubectl apply -f k8s/gateway/
	kubectl rollout status deployment/ai-gateway -n $(NAMESPACE)

# rolls back the gateway deployment one revision
rollback:
	kubectl rollout undo deployment/ai-gateway -n $(NAMESPACE)

# install monitoring stack (OTel collector + Grafana)
monitoring:
	kubectl apply -f k8s/monitoring/

clean:
	rm -rf bin/
