#!/bin/sh
# govulncheck over the whole module: the continuous vulnerability check for
# rhctl's dependency surface (ticket 27).
#
# Convention: FAILURES BLOCK. An "affected" finding means a reachable
# vulnerable code path (govulncheck reports call-graph reachability, not
# mere presence) — upgrade the toolchain/dependency or record an explicit
# accepted-risk note in the deferring ticket. Unreachable module-level
# findings don't block but should shrink over time.
#
# Requires the toolchain named in go.mod (or newer) so stdlib findings are
# judged against the Go version we actually build with.
set -e
cd "$(dirname "$0")/.."

goMod=$(awk '/^go /{print $2; exit}' go.mod)

# Locate a go binary whose version satisfies go.mod; prefer the real
# toolchain over the older `go` some distros leave on PATH.
goBin=$(command -v go || true)
for cand in "$(command -v go || true)" "$HOME/go/bin/go${goMod}" "$(command -v "go${goMod}" || true)"; do
	[ -n "$cand" ] || continue
	if "${cand}" version 2>/dev/null | grep -q "go${goMod%%.*}${goMod#*.}" 2>/dev/null; then
		goBin="$cand"
		break
	fi
done
[ -n "$goBin" ] || { echo "no suitable go toolchain (need go${goMod}+)" >&2; exit 1; }
GOROOT=$("${goBin}" env GOROOT)
PATH="${GOROOT}/bin:${PATH}"
export PATH

if ! command -v govulncheck >/dev/null 2>&1; then
	echo "installing govulncheck..."
	"${goBin}" install golang.org/x/vuln/cmd/govulncheck@latest
	PATH="${PATH}:$("${goBin}" env GOPATH)/bin"
	export PATH
fi

exec govulncheck ./...
