#!/bin/sh
# build.sh: static release binaries for the two supported platforms.
# Output lands in dist/. CGO is off (modernc.org/sqlite is pure Go), so the
# binaries are fully static and portable.
set -e
cd "$(dirname "$0")"
export CGO_ENABLED=0
mkdir -p dist
# Stamp the version into both binaries; "dev" when git info is unavailable.
version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
for GOOS_ARCH in linux/amd64 linux/arm64; do
	GOOS=${GOOS_ARCH%/*}
	GOARCH=${GOOS_ARCH#*/}
	go build -trimpath -ldflags="-s -w -X main.version=$version" \
		-o dist/rhctl-server-$GOOS-$GOARCH ./cmd/rhctl-server
	go build -trimpath -ldflags="-s -w -X main.version=$version" \
		-o dist/rhctl-client-$GOOS-$GOARCH ./cmd/rhctl-client
	echo "built dist/rhctl-server-$GOOS-$GOARCH dist/rhctl-client-$GOOS-$GOARCH"
done

# SHA256SUMS for the release assets (consumed by scripts/install.sh).
cd dist
sha256sum rhctl-*-linux-* > SHA256SUMS
echo "wrote dist/SHA256SUMS"
