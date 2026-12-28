#!/bin/sh
# rhctl client installer: download, verify, and install the rhctl-client
# binary for this machine from the rhctl release site.
#
# Usage:
#   curl -fsSL https://EXAMPLE/install.sh | sh
# or download first, inspect, then run — always an option and the safer one:
#   curl -fsSLO https://EXAMPLE/install.sh && sh install.sh
#
# Overridable variables (env or edited copy):
#   RHCTL_BASE_URL   where release assets live
#   RHCTL_VERSION    release tag; "latest" follows the latest release
#   RHCTL_INSTALL_TO install directory (default /usr/local/bin; falls back
#                    to ~/.local/bin when not root and no sudo)
#   RHCTL_ELEVATE    optional non-interactive privilege wrapper (e.g. doas;
#                    default sudo)
#
# The script never pipes a binary to a shell: it downloads, verifies the
# SHA-256 against the published SHA256SUMS, then installs. Any failure
# leaves nothing half-installed.
set -eu

RHCTL_BASE_URL="${RHCTL_BASE_URL:-https://github.com/epiclabs-cc/rhctl/releases/download}"
RHCTL_VERSION="${RHCTL_VERSION:-latest}"
RHCTL_INSTALL_TO="${RHCTL_INSTALL_TO:-}"

trap 'rm -rf "$tmp"' EXIT
tmp=$(mktemp -d) || exit 1
# NOTE: the arch mapping below mirrors build.sh's linux/amd64, linux/arm64
# loop — keep the two in sync.

say() { printf '%s\n' "$*" >&2; }
die() { say "install.sh: error: $*"; exit 1; }

need_cmd() { command -v "$1" >/dev/null 2>&1 || die "required command not found: $1"; }

# --- platform -------------------------------------------------------------
os=$(uname -s)
[ "$os" = "Linux" ] || die "this installer supports Linux only (got $os)"

case $(uname -m) in
	x86_64)  arch=amd64 ;;
	aarch64|arm64) arch=arm64 ;;
	*) die "unsupported architecture: $(uname -m) (supported: x86_64, aarch64/arm64)" ;;
esac

# --- download URLs --------------------------------------------------------
case $RHCTL_VERSION in
	latest)
		# Follow the latest-release redirect; no jq needed.
		need_cmd curl
		need_cmd grep
		need_cmd sed
		tag=$(curl -fsSLI -o /dev/null \
			-H "Accept: application/vnd.github+json" \
			-w '%{url_effective}\n' \
			"https://github.com/epiclabs-cc/rhctl/releases/latest" |
			sed 's#.*/tag/##' | grep .) ||
			die "could not determine latest release (check network or set RHCTL_VERSION)"
		;;
	*) tag=$RHCTL_VERSION ;;
esac
[ -n "$tag" ] || die "empty release tag"

asset="rhctl-client-linux-$arch"
base="$RHCTL_BASE_URL/$tag"

fetch() { curl -fSL --proto '=https' --tlsv1.2 -o "$2" "$1" ||
	die "download failed: $1"; }
fetch "$base/$asset"            "$tmp/$asset"
fetch "$base/SHA256SUMS"        "$tmp/SHA256SUMS"

# --- verify ---------------------------------------------------------------
# SHA256SUMS is unsigned in v1.x — a compromise of the release host could
# swap both file and checksums. Better than nothing; noted as known gap.
# The checksum file lists well-known filenames only; parse the matching
# line instead of eval'ing anything.
sums=$(grep " $asset\$" "$tmp/SHA256SUMS" | tail -n 1) ||
	die "$asset not listed in SHA256SUMS"
want=$(printf '%s' "$sums" | cut -d' ' -f1)
[ ${#want} -eq 64 ] || die "malformed checksum entry for $asset"

need_cmd sha256sum
got=$(sha256sum "$tmp/$asset" | cut -d' ' -f1)
[ "$got" = "$want" ] ||
	die "checksum mismatch for $asset: want $want got $got (do not install)"

# --- install --------------------------------------------------------------
if [ -z "$RHCTL_INSTALL_TO" ]; then
	if [ "$(id -u)" = 0 ]; then
		RHCTL_INSTALL_TO=/usr/local/bin
	elif command -v sudo >/dev/null 2>&1; then
		RHCTL_INSTALL_TO=/usr/local/bin
	elif [ -n "${RHCTL_ELEVATE:-}" ] && command -v "$RHCTL_ELEVATE" >/dev/null 2>&1; then
		RHCTL_INSTALL_TO=/usr/local/bin   # via $RHCTL_ELEVATE below
	else
		RHCTL_INSTALL_TO=$HOME/.local/bin
	fi
fi

name=rhctl-client
dst=$RHCTL_INSTALL_TO/$name

# Windows-style line endings or a preexisting dir would both be trouble.
if [ -e "$dst" ] && [ ! -f "$dst" ]; then
	die "$dst exists and is not a regular file; refusing to overwrite"
fi

install_bin() {
	mkdir -p "$RHCTL_INSTALL_TO" 2>/dev/null || true
	mv "$tmp/$asset" "$dst" && chmod 0755 "$dst"
}

if [ "$(id -u)" = 0 ]; then
	install_bin || die "install to $dst failed"
elif [ "$RHCTL_INSTALL_TO" = "$HOME/.local/bin" ]; then
	mkdir -p "$RHCTL_INSTALL_TO"
	install_bin || die "install to $dst failed"
	say "installed to $dst — make sure it is on your PATH"
else
	# Need privilege: run the same guarded steps elevated, non-interactively
	# when a wrapper is configured, else via sudo -n (fails visibly if a
	# password would be needed rather than hanging a piped curl).
	elevate() {
		if [ -n "${RHCTL_ELEVATE:-}" ]; then
			"$RHCTL_ELEVATE" "$@"
		else
			sudo -n "$@"
		fi
	}
	cp "$tmp/$asset" "$tmp/$name"
	elevate mkdir -p "$RHCTL_INSTALL_TO" ||
		die "cannot create $RHCTL_INSTALL_TO (need root; run with sudo, or set RHCTL_INSTALL_TO=$HOME/.local/bin)"
	# install(1) sets mode atomically with the copy, so a failed chmod can
	# never leave an installed-but-unexecutable binary behind.
	elevate install -m 0755 "$tmp/$name" "$dst" ||
		die "cannot write $dst (need root; run with sudo, or set RHCTL_INSTALL_TO=$HOME/.local/bin)"
fi

say "installed $asset ($tag) as $dst"
say "next steps:"
say "  1. get an enrollment token from your operator"
say "  2. RHCTL_TOKEN='rh-...' $dst -server SERVER:7781"
say "  3. open http://127.0.0.1:7780 and approve sessions there"
say "  or run as a systemd service instead — see the README (unit in"
say "  packaging/systemd/)"

