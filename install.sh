#!/bin/sh
# Install Dogumentor (the dgm command) from the latest GitHub release:
#   curl -fsSL https://raw.githubusercontent.com/jakobluthman95/dogumentor/main/install.sh | sh
#
# Options (environment variables):
#   DGM_VERSION      release to install, e.g. v0.1.0 (default: latest)
#   DGM_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#   DGM_DOWNLOAD_URL where to download the archives from (for testing)
set -eu

REPO="jakobluthman95/dogumentor"
INSTALL_DIR="${DGM_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
fail() { printf 'dgm install: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail "unsupported OS $(uname -s); build from source instead (see the README)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "unsupported CPU $(uname -m); build from source instead (see the README)" ;;
esac

tag="${DGM_VERSION:-latest}"
if [ "$tag" = latest ]; then
  # /releases/latest redirects to /releases/tag/<tag>
  url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest") ||
    fail "could not reach GitHub"
  case "$url" in
    */releases/tag/*) tag="${url##*/}" ;;
    *) fail "no releases published yet; build from source instead (see the README)" ;;
  esac
fi
case "$tag" in v*) ;; *) tag="v$tag" ;; esac

base="${DGM_DOWNLOAD_URL:-https://github.com/$REPO/releases/download/$tag}"
archive="dogumentor_${tag#v}_${os}_${arch}.tar.gz"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

say "Downloading Dogumentor $tag ($os/$arch)..."
curl -fsSL -o "$tmp/$archive" "$base/$archive" || fail "download failed: $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "download failed: $base/checksums.txt"

expected=$(grep " $archive\$" "$tmp/checksums.txt" | cut -d' ' -f1)
[ -n "$expected" ] || fail "$archive is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | cut -d' ' -f1)
else
  actual=$(shasum -a 256 "$tmp/$archive" | cut -d' ' -f1)
fi
[ "$expected" = "$actual" ] || fail "checksum mismatch for $archive"

tar -xzf "$tmp/$archive" -C "$tmp" dgm
mkdir -p "$INSTALL_DIR"
mv "$tmp/dgm" "$INSTALL_DIR/dgm"
chmod 755 "$INSTALL_DIR/dgm"
say "Installed $("$INSTALL_DIR/dgm" --version) to $INSTALL_DIR/dgm"
if [ -e "$INSTALL_DIR/mdv" ]; then
  say ""
  say "mdv is now called Dogumentor, and its command is dgm. The old $INSTALL_DIR/mdv"
  say "is no longer updated; remove it with: rm \"$INSTALL_DIR/mdv\""
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    say ""
    say "$INSTALL_DIR is not on your PATH. Add it, for example:"
    say "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc && source ~/.zshrc"
    ;;
esac

say ""
say "Next:"
say "  dgm init            choose the docs folder (Notion and GitHub are optional)"
say "  dgm skill install   teach your AI agent to use Dogumentor"
say "  dgm doctor          check everything"
