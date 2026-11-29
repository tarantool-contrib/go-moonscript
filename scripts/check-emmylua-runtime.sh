#!/usr/bin/env bash
# Checks the generated EmmyLua stubs of the corpus against the corpus's
# compiled code running on LuaJIT (internal/emmyoracle, `corpus
# -emmylua-runtime`), a search for counterexamples.
#
# Usage: scripts/check-emmylua-runtime.sh DIR
#
# DIR is the -emmylua-out directory of `corpus -emmylua -emmylua-out DIR`
# (its generated/ and code/ trees); the report goes to
# DIR/runtime-report.txt. The corpus's code runs only in a container: no
# network, a read-only file system (the data too), no capability, a user
# that is not root, limits of memory, CPUs and processes; LuaJIT has no C
# module, FFI, io, os, debug, loadfile nor dofile, and an instruction
# limit (harness.lua).
#
# Environment:
#   EMMYLUA_RUNTIME_IMAGE  image (default emmylua-luajit:24.04, built from
#                          scripts/emmylua/LuaJIT.Dockerfile when missing)
#   JOBS                   parallel modules (default 4)
set -euo pipefail

dir=${1:?usage: $0 DIR}
dir=$(cd "$dir" && pwd)
root=$(cd "$(dirname "$0")/.." && pwd)
image=${EMMYLUA_RUNTIME_IMAGE:-emmylua-luajit:24.04}
jobs=${JOBS:-4}

if ! docker image inspect "$image" >/dev/null 2>&1; then
	docker build -q -t "$image" -f "$root/scripts/emmylua/LuaJIT.Dockerfile" "$root/scripts/emmylua" >/dev/null
fi

bin=$(mktemp -d "${TMPDIR:-/tmp}/check-emmylua-runtime.XXXXXX")
trap 'rm -rf "$bin"' EXIT
(cd "$root" && CGO_ENABLED=0 go build -o "$bin/corpus" ./internal/tools/corpus)
: >"$dir/runtime-report.txt"

docker run --rm --network none --read-only --tmpfs /tmp:size=512m \
	--memory 4g --cpus "$jobs" --pids-limit 256 --cap-drop ALL --security-opt no-new-privileges \
	--user "$(id -u):$(id -g)" \
	-v "$bin/corpus:/usr/local/bin/corpus:ro" -v "$dir:/data:ro" \
	-v "$dir/runtime-report.txt:/out/runtime-report.txt" \
	"$image" timeout 3h corpus -emmylua-runtime /data -emmylua-runtime-report /out/runtime-report.txt \
	-j "$jobs" -timeout 20s
