#!/usr/bin/env bash
# Local build with the version from git (git describe): e.g. 1.0.0 on a tag, 1.0.0-3-g657c1cf after it.
# Without a version (plain go build) the binary is "dev" and does not propose updates on its own.
set -euo pipefail
cd "$(dirname "$0")/.."
version="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
version="${version#v}"
out="${1:-hobstack}"
# On macOS a binary run outside HobStack.app is shown by its file name (Mission Control, Cmd+Tab, the Dock): name it
# HobStack. The file system ignores case, so ./hobstack keeps working.
if [ -z "${1:-}" ] && [ "$(uname -s)" = "Darwin" ]; then
  out="HobStack"
fi
# Built beside it, then swapped in at once: a running HobStack's agents start this very file for every command they run
# (hobstack command-check), so it must never be missing, not even while it builds.
new="${out}.new-$$"
trap 'rm -f "$new"' EXIT
go build -ldflags "-X hobstack/internal/config.Version=${version}" -o "$new" ./cmd/hobstack
# a rename over a file spelled "hobstack" would keep that spelling: only then the old one goes first
if [ "$out" = "HobStack" ] && ls | grep -qx hobstack; then rm -f hobstack; fi
mv -f "$new" "$out"
echo "built ${out} ${version}"
