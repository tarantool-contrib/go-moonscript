#!/usr/bin/env bash
# Checks moonc's EmmyLua output with emmylua_check 0.25.1 (the version
# Tarantool pins) in Docker: the golden stubs and annotated Lua in
# moonscript/testdata/emmylua/ (kept up to date by `go test
# ./moonscript/emmylua`) and the Lua code in
# moonscript/testdata/emmylua/consumers/ that uses them.
#
#   1. stubs: every stub, read as code (without its ---@meta line, emmylua
#      checks nothing in a meta file), has no diagnostic but the ones an
#      empty function body gets (unused, missing-return) and type-not-found
#      for the parent of a class that is another module's;
#   2. consumers: the consumers, with the stubs as a library, get the
#      diagnostics their "-- want: CODE, ..." comments name, on those lines,
#      and no other;
#   3. both: with the modules' compiled Lua in the workspace too, nothing
#      is reported twice or in conflict (no duplicate-*, no inject-field):
#      in 3 the compiled modules are the same modules as the stubs (which
#      of them a require gets is emmylua's choice, by the order it reads
#      files), in 3b they are in build/, the runtime's package.path, not a
#      root of the tool, and the consumers' diagnostics are those of 2;
#   4. annotated: the Lua compiled with --emmylua-annotate has no
#      diagnostic about its annotations, alone and with the consumers (-v
#      prints how their diagnostics differ from 2).
#
# Usage: scripts/check-emmylua.sh [-v]   (-v: print every diagnostic)
#
# Environment:
#   EMMYLUA_IMAGE  image (default emmylua-oracle:0.25.1, built from
#                  scripts/emmylua/Dockerfile when missing)
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
verbose=false
[ "${1:-}" = -v ] && verbose=true
image=${EMMYLUA_IMAGE:-emmylua-oracle:0.25.1}
data=$root/moonscript/testdata/emmylua

if ! docker image inspect "$image" >/dev/null 2>&1; then
	docker build -t "$image" "$root/scripts/emmylua"
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/check-emmylua.XXXXXX")
trap 'rm -rf "$work"' EXIT

(cd "$root" && go build -o "$work/moonc" ./cmd/moonc)

# the doc-related codes: none of them may appear anywhere
doc_codes='syntax-error doc-syntax-error type-not-found annotation-usage-error
undefined-doc-param duplicate-type duplicate-doc-field duplicate-set-field
circle-doc-class missing-type-argument'
# what an empty function body of a stub read as code gets
stub_codes='unused missing-return'

# 1. stubs: one workspace per stub of a spec input (their classes share
# names), one for the modules' stubs (they require each other)
mkdir -p "$work/1/modules"
(cd "$data/stubs" && find . -name '*.lua' | while read -r f; do
	mkdir -p "$work/1/modules/$(dirname "$f")"
	sed '/^---@meta/d' "$f" >"$work/1/modules/$f"
done)
for f in "$data"/spec/*.lua; do
	d=$work/1/spec-$(basename "$f" .lua)
	mkdir -p "$d"
	sed '/^---@meta/d' "$f" >"$d/$(basename "$f")"
done

# the stub directory, a library outside the workspaces
mkdir -p "$work/defs"
cp -r "$data/stubs" "$work/defs/stubs"

# 2. consumers with the stubs as a library
mkdir -p "$work/2"
cp -r "$data/consumers" "$work/2/consumers"

# 3. the same, and the compiled modules in the workspace: in 3 as the same
# modules as the stubs, in 3b in build/, the runtime's package.path, not a
# root of the tool
cp -r "$work/2" "$work/3"
cp -r "$work/2" "$work/3b"
(cd "$data/modules" && "$work/moonc" -t "$work/3" . >/dev/null)
(cd "$data/modules" && "$work/moonc" -t "$work/3b/build" . >/dev/null)

# 4. the annotated modules, alone and with the consumers
mkdir -p "$work/4/alone" "$work/4/consumers"
cp -r "$data/annotated/." "$work/4/alone/"
cp -r "$data/annotated/." "$work/4/consumers/"
cp -r "$data/consumers" "$work/4/consumers/consumers"

for d in "$work"/1/* "$work/4/alone" "$work/4/consumers"; do
	echo '{"runtime":{"version":"LuaJIT"}}' >"$d/.emmyrc.json"
done
for d in "$work/2" "$work/3" "$work/3b"; do
	echo '{"runtime":{"version":"LuaJIT"},"workspace":{"library":["/work/defs/stubs"]}}' >"$d/.emmyrc.json"
done

# each workspace: emmylua_check exits 0 (no error) or 1 (errors) with its
# JSON report written; anything else (a timeout, a crash, no report, a
# workspace without Lua, where it reports nothing) fails the run
if ! docker run --rm --network none --user "$(id -u):$(id -g)" -v "$work:/work" "$image" sh -c '
	set -eu
	cd /work
	: >diagnostics.tsv
	for d in 1/* 2 3 3b 4/alone 4/consumers; do
		out=$(echo "$d" | tr / _).json
		if [ -z "$(find "/work/$d" -name "*.lua" | head -n 1)" ]; then
			echo "$d: no Lua file" >&2
			exit 1
		fi
		rc=0
		timeout 300 emmylua_check -f json --output "/work/$out" "/work/$d" >/dev/null 2>"/work/$out.err" || rc=$?
		case $rc in
		0 | 1) ;;
		*)
			echo "$d: emmylua_check exited with $rc" >&2
			tail -n 20 "/work/$out.err" >&2
			exit 1
			;;
		esac
		if ! jq -e "type == \"array\"" "/work/$out" >/dev/null; then
			echo "$d: no JSON report" >&2
			exit 1
		fi
		jq -r --arg d "$d" ".[] | .file as \$f | .diagnostics[] |
			\"\(\$d)\t\(\$f | sub(\"^/work/\(\$d)/\"; \"\"))\t\(.range.start.line + 1)\t\(.code)\t\(.message)\"" \
			"/work/$out" >>/work/diagnostics.tsv
	done
'; then
	echo "FAIL: emmylua_check did not check every workspace"
	exit 1
fi

status=0
fail() {
	echo "FAIL: $*"
	status=1
}
$verbose && cat "$work/diagnostics.tsv"

# external RUN FILE MSG: the type a type-not-found message names is the
# parent of a class of the stub FILE: a class of another module, which a
# stub read alone does not declare
external() {
	local name
	name=$(sed -n "s/^Type '\(.*\)' not found.*/\1/p" <<<"$3")
	name=${name%.Class}
	[ -n "$name" ] && grep -q -E "^---@class [^ ]+: ${name//./\\.}(\.Class)?\$" "$work/$1/$2"
}

# no doc diagnostic anywhere
while IFS=$'\t' read -r run file line code msg; do
	case $run in
	1/*) if [ "$code" = type-not-found ] && external "$run" "$file" "$msg"; then continue; fi ;;
	esac
	for c in $doc_codes; do
		[ "$code" = "$c" ] && fail "$run/$file:$line: $code: $msg"
	done
	case $run in
	1/*)
		ok=false
		for c in $stub_codes; do [ "$code" = "$c" ] && ok=true; done
		$ok || fail "stub $run/$file:$line: $code: $msg"
		;;
	3 | 3b)
		case $code in duplicate-* | inject-field) fail "both ($run): $file:$line: $code: $msg" ;; esac
		;;
	esac
done <"$work/diagnostics.tsv"

# the consumers' diagnostics: what their want comments name
want() {
	for f in "$data"/consumers/*.lua; do
		grep -n -- '-- want: ' "$f" | while IFS=: read -r line rest; do
			codes=${rest##*-- want: }
			for c in ${codes//,/ }; do
				printf 'consumers/%s\t%s\t%s\n' "$(basename "$f")" "$line" "$c"
			done
		done
	done | sort
}
got() {
	awk -F'\t' -v run="$1" '$1 == run && $2 ~ /^consumers\// { print $2 "\t" $3 "\t" $4 }' "$work/diagnostics.tsv" |
		grep -v -E $'\t(unused|unused-local)$' | sort
}
want >"$work/want"
for run in 2 3b; do
	got "$run" >"$work/got-$run"
	if ! diff -u "$work/want" "$work/got-$run" >"$work/diff-$run"; then
		fail "consumers ($run): the diagnostics differ from the want comments"
		cat "$work/diff-$run"
	fi
done
if $verbose; then
	for run in 3 4/consumers; do
		got "$run" >"$work/got"
		if ! diff -u "$work/want" "$work/got" >"$work/diff"; then
			echo "note: the consumers in $run get:"
			cat "$work/diff"
		fi
	done
fi

n=$(wc -l <"$work/diagnostics.tsv")
if [ $status = 0 ]; then
	echo "check-emmylua: ok ($n diagnostics, all expected)"
fi
exit $status
