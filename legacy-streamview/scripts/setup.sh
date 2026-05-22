#!/usr/bin/env bash
# Run this script to install Go and verify the project builds.
# Usage: bash scripts/setup.sh

set -e

GO_VERSION="1.22.4"
ARCH="linux-amd64"
TARBALL="go${GO_VERSION}.${ARCH}.tar.gz"
DOWNLOAD_URL="https://go.dev/dl/${TARBALL}"

echo "==> Installing Go ${GO_VERSION}"

if command -v go &>/dev/null; then
    CURRENT=$(go version | awk '{print $3}' | sed 's/go//')
    echo "    Go already installed: ${CURRENT}"
else
    echo "    Downloading ${TARBALL}..."
    wget -q --show-progress "${DOWNLOAD_URL}" -O "/tmp/${TARBALL}"

    echo "    Extracting to /usr/local/go..."
    sudo rm -rf /usr/local/go
    sudo tar -C /usr/local -xzf "/tmp/${TARBALL}"
    rm "/tmp/${TARBALL}"

    # add to PATH for this session and future sessions
    export PATH="$PATH:/usr/local/go/bin"

    PROFILE="${HOME}/.bashrc"
    if ! grep -q '/usr/local/go/bin' "${PROFILE}" 2>/dev/null; then
        echo 'export PATH=$PATH:/usr/local/go/bin' >> "${PROFILE}"
        echo "    Added /usr/local/go/bin to ${PROFILE}"
    fi
fi

echo "    $(go version)"

echo ""
echo "==> Verifying project builds"
cd "$(dirname "$0")/.."
go build ./...
echo "    Build OK"

echo ""
echo "==> Done. Run the engine with:"
echo "    go run ./cmd/engine"
