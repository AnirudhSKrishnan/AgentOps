#!/usr/bin/env bash
# One-shot setup: installs Go, kubectl, kind (local K8s), and verifies the build.
# Run as: bash scripts/setup.sh

set -euo pipefail

GO_VERSION="1.22.4"
KUBECTL_VERSION="v1.29.0"
KIND_VERSION="v0.22.0"
ARCH="linux/amd64"

install_go() {
    if command -v go &>/dev/null; then
        echo "go already installed: $(go version)"
        return
    fi
    echo "==> Installing Go ${GO_VERSION}"
    TARBALL="go${GO_VERSION}.linux-amd64.tar.gz"
    wget -q --show-progress "https://go.dev/dl/${TARBALL}" -O "/tmp/${TARBALL}"
    sudo rm -rf /usr/local/go
    sudo tar -C /usr/local -xzf "/tmp/${TARBALL}"
    rm "/tmp/${TARBALL}"
    export PATH="$PATH:/usr/local/go/bin"
    PROFILE="${HOME}/.bashrc"
    grep -q '/usr/local/go/bin' "${PROFILE}" 2>/dev/null || \
        echo 'export PATH=$PATH:/usr/local/go/bin' >> "${PROFILE}"
    echo "    go $(go version)"
}

install_kubectl() {
    if command -v kubectl &>/dev/null; then
        echo "kubectl already installed: $(kubectl version --client --short 2>/dev/null || kubectl version --client)"
        return
    fi
    echo "==> Installing kubectl ${KUBECTL_VERSION}"
    curl -sLO "https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/amd64/kubectl"
    chmod +x kubectl
    sudo mv kubectl /usr/local/bin/kubectl
    echo "    kubectl $(kubectl version --client --short 2>/dev/null)"
}

install_kind() {
    if command -v kind &>/dev/null; then
        echo "kind already installed: $(kind version)"
        return
    fi
    echo "==> Installing kind ${KIND_VERSION} (local Kubernetes cluster)"
    curl -sLo kind "https://kind.sigs.k8s.io/dl/${KIND_VERSION}/kind-linux-amd64"
    chmod +x kind
    sudo mv kind /usr/local/bin/kind
    echo "    $(kind version)"
}

install_go
install_kubectl
install_kind

echo ""
echo "==> Verifying project"
cd "$(dirname "$0")/.."
go mod tidy
go build ./...
echo "    Build OK"

echo ""
echo "==> Optional: start a local Kubernetes cluster"
echo "    kind create cluster --name ai-gateway"
echo ""
echo "==> Run the gateway"
echo "    make run"
echo "    # or: go run ./cmd/gateway"
echo ""
echo "==> Deploy to cluster"
echo "    kubectl apply -f k8s/rbac/"
echo "    kubectl apply -f k8s/gateway/"
