#!/bin/sh
# Look inside a local dev build of the Dogumentor app (make desktop-dev-install).
#
#   debug.sh eval '<javascript>'   run JavaScript in the app's page; `dgm` has helpers
#                                  (dgm.q, dgm.qa, dgm.click, dgm.byText, dgm.waitFor, dgm.text, dgm.sleep)
#   debug.sh logs [since]          the page's console and errors (JSON), after sequence number `since`
#   debug.sh shot [file.png]       a screenshot of the app window (needs Screen Recording permission)
set -eu
here=$(cd "$(dirname "$0")" && pwd)
sock="${XDG_CONFIG_HOME:-$HOME/.config}/dogumentor/desktop-$(printf '%s' "$(dgm --dir)" | shasum -a 256 | cut -c1-8).sock"
[ -S "$sock" ] || sock=$(ls -t "${XDG_CONFIG_HOME:-$HOME/.config}"/dogumentor/desktop-*.sock 2>/dev/null | head -1)

case "${1:-}" in
eval)
	printf '%s' "${2:?javascript}" | curl -sS --unix-socket "$sock" --data-binary @- "http://dogumentor/debug/eval?timeout=${3:-20}"
	echo ;;
logs)
	curl -sS --unix-socket "$sock" "http://dogumentor/debug/logs?since=${2:-0}"
	echo ;;
shot)
	out="${2:-/tmp/dogumentor.png}"
	bin="${TMPDIR:-/tmp}/dgm-winid"
	[ -x "$bin" ] || swiftc -O "$here/winid.swift" -o "$bin"
	id=$("$bin" Dogumentor | head -1)
	[ -n "$id" ] || { echo "Dogumentor isn't open" >&2; exit 1; }
	# macOS doesn't draw hidden windows, so bring the app forward for a moment.
	prev=$(osascript -e 'tell application "System Events" to get name of first application process whose frontmost is true' 2>/dev/null || true)
	osascript -e 'tell application "Dogumentor" to activate' >/dev/null 2>&1 || true
	sleep "${SHOT_WAIT:-0.8}"
	screencapture -x -o -l "$id" "$out" 2>/dev/null || { sleep 1; screencapture -x -o -l "$id" "$out"; }
	[ -n "$prev" ] && [ "$prev" != "Dogumentor" ] && osascript -e "tell application \"$prev\" to activate" >/dev/null 2>&1 || true
	echo "$out" ;;
*)
	sed -n '2,8p' "$0"; exit 2 ;;
esac
