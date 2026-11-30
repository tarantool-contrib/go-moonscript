# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

The first version: a native Go port of MoonScript v0.8.0, in the monorepo
of the Go Lua tooling of tarantool-contrib.

### Changed

- The repository is the monorepo of the Go Lua tooling (to be renamed),
  one Go module, `github.com/tarantool-contrib/go-moonscript`:
  - the gopher-lua fork moves from `third_party/gopher-lua` to `lua/`:
    its packages are `.../lua`, `.../lua/ast`, `.../lua/parse`,
    `.../lua/scope`, `.../lua/format`, `.../lua/flow`, `.../lua/sandbox`
    and `.../lua/pm`;
  - the MoonScript packages move from the root to `moonscript/`:
    `.../moonscript` (`ToLua`), `.../moonscript/parse`,
    `.../moonscript/compiler`, `.../moonscript/lint`,
    `.../moonscript/runtime`, `.../moonscript/ast`, with their
    `testdata/`; `cmd/moonc` and `cmd/moon` stay where they are;
  - [go-luascope](https://github.com/bigbes/go-luascope) is `luascope/`
    and [go-luamerge](https://github.com/tarantool/go-luamerge) is
    `luamerge/`, imported with their history; luamerge parses with the
    fork instead of gopher-lua v1.1.2 (see `luamerge/CHANGELOG.md`).
- `moonscript.patch`, the full diff of the fork against gopher-lua v1.1.2
  with its list of changes, is gone: the list is `lua/CHANGES.md`, and
  `scripts/diff-upstream.sh` prints the diff (it replaces
  `scripts/gen-gopher-lua-patch.sh` and its CI check).
- The module requires Go 1.26.5 (luamerge's dependency jsonschema
  v0.9.8 does) and has dependencies, luamerge's: go-config, pflag and
  testify.
- CI runs, for a pull request, what its change affects:
  `internal/tools/affected` selects the packages whose tests the change
  reaches (through imports, tests and the data tests read, a table checked
  under strace by `scripts/ci/check-data-deps.sh`) and the jobs of the
  trees it touches. Everything runs on master, nightly (with short fuzz
  runs), on demand, with the label `full-ci`, and before a release; the
  single required check is `ci-ok`. A change of `lua/` without an entry
  in `lua/CHANGES.md` fails unless labelled `no-changelog`. luamerge's
  tests run on lua5.1 and LuaJIT only. `scripts/ci/run.sh` runs the
  jobs' commands locally.

### Added

- The compiler, `moonscript.ToLua`: MoonScript to Lua, with output
  byte-identical to upstream `moonc` 0.8.0, including line tables
  (`--correlate` too) and parse and compile error messages.
- The parser (`parse`), generated from a transcription of the upstream
  grammar, with upstream's parse trees and error positions.
- The linter (`lint`, `moonc -l`): global access, unused variables, constant
  assignment and import overwrite checks, `lint_config` whitelists, both
  output formats.
- `moonc`, with upstream's options: `-p`, `-o`, `-t`, `-T`, `-X`, `-b`,
  `--correlate`, stdin, directories, and the same usage and error texts.
- EmmyLua for the compiled modules (#6): `moonc --emmylua-stubs DIR`
  writes a `---@meta` stub per module (its classes as an instance type and
  a class object type, with the constructor, methods, fields, class
  variables and `__name`, `__base`, `__parent`, `__class`, a field
  optional unless every path of `new` assigns it a value that is not nil;
  its functions' parameters, a default making one optional, and results,
  `any ...` for a call they end with; the globals of `export`; the value
  the file returns; what a branch or a loop may assign is `any`), and
  `moonc --emmylua-annotate` writes the same annotations into the
  compiled Lua, the line map counting them. The
  EmmyLua annotations written in the `.moon` comments (`---@param`,
  `---@return`, `---@class`, any `---@` tag, `---|` and `---`
  descriptions) bind by EmmyLua's rule and go in as written, replacing the
  generated ones; they are read by `lua/doc` as emmylua 0.25.1 reads them,
  and moonc warns of a malformed one at its line of the source
  (`emmylua.Problems`). Go API: `moonscript.EmmyLuaStub`,
  `moonscript.Options.EmmyLuaAnnotate`, package `moonscript/emmylua`, and
  `parse.Parse` with `parse.Options{Comments: true}`, which keeps the
  comments of the source (the tree is the same). Checked with
  emmylua_check 0.25.1 (`scripts/check-emmylua.sh`), against the compiled
  Lua running on Lua 5.1, LuaJIT and the VM, and over the corpus
  (`corpus -emmylua`, and `scripts/check-emmylua-runtime.sh` against its
  code running on LuaJIT). `moonc` fails before writing anything when a stub
  would go where compiled code goes (`--emmylua-stubs` the directory of
  `-t`, by any name, or `-o` a stub).
- `moon` and the `runtime` package: MoonScript on gopher-lua, with the
  upstream Lua modules (`moonscript`, `moonscript.base`, `moonscript.errors`,
  `moonscript.util`, `moon`, ...), the `.moon` loader, line tables and
  traceback rewriting, and `moon -c` coverage.
- A patched gopher-lua v1.1.2 in `lua/`, moved towards
  PUC Lua 5.1 (and LuaJIT 2.1's extensions where they don't change 5.1
  programs), each change tested against real Lua 5.1/LuaJIT and listed with
  its source in `lua/CHANGES.md`:
  - upvalues are no longer closed for frames that survive an error caught
    by `pcall`; `debug.sethook`/`debug.gethook`; luac's line numbers;
  - the table engine in Lua 5.1's layout (`#`, `next`, `pairs` order, sparse
    integer keys without huge arrays), about a third faster;
  - Lua 5.1's pattern matcher (frontier patterns, set syntax, limits,
    cancellation, linear `gsub`, a pattern cache), about twice as fast;
  - coroutine fixes (yield boundaries, resume values, error texts, context
    leaks); compiler fixes (evaluation order, jumps, `for`, upvalue
    limits, numerals); `string.format`, number formatting, `tonumber`,
    `os.date`, `io.open`/`popen`, `table.*` as in Lua 5.1;
  - fixes collected from other gopher-lua forks and pull requests.
- A dialect option for the VM, `lua.Options{Dialect: ...}` /
  `runtime.StateOptions`: PUC Lua 5.1.5 (the default) or LuaJIT 2.1 (its
  syntax and library extensions: `goto`, `bit`, `jit`, `table.new`, ...;
  no FFI). Its numerals and `tonumber` follow LuaJIT's `lj_strscan`
  (binary `0b101`, hexadecimal floats, `inf`/`nan`, correct rounding); the
  FFI's numerals `1LL`, `1ULL` and `12.5i` parse, as with `luajit`, and
  evaluating one is a runtime error ("64-bit integer literal '1LL' needs
  the FFI, which is not supported").
- `MOON_LUA=luajit` runs `moon` in the LuaJIT 2.1 dialect, checked against
  upstream `moon` run by `luajit` (`testdata/*/ref_luajit/`); unset or
  `lua51` is Lua 5.1, any other value an error. Upstream's command line is
  unchanged.
- PUC Lua 5.1's error messages (variable names, argument errors, error
  levels), syntax error messages and limits (a port of `lparser.c` /
  `lj_parse.c` replaces the yacc grammar), the missing 5.1 functions
  (`gcinfo`, `table.foreach`, `string.dump`, ...), liolib's io with
  buffered stdout, `math.random` sequences equal to PUC's (and LuaJIT's in
  its dialect), weak tables, `__gc` and `newproxy`, and an optional memory
  limit (`Options.MemoryLimit`) that raises "not enough memory".
- `internal/luasuites`: the official Lua 5.1 tests, lua-Harness and
  LuaJIT-tests run against the VM, with every outcome pinned.
- `internal/tools/luabench`: LuaJIT's benchmark suite and MoonScript
  benchmarks on the VM, PUC Lua 5.1 and LuaJIT.
- The real-world corpus check in CI (the `corpus` job,
  `scripts/check-corpus.sh`): 19,960 MoonScript files of 1,609 GitHub
  repositories and 55,595 mutants of them, against upstream moonc 0.8.0's
  parse trees, Lua output, error messages and lint reports. The sources
  are not committed: `testdata/corpus/manifest.tsv` pins them (repository,
  commit, path, sha256, git blob id), `testdata/corpus/expected.tsv` holds
  digests of the reference outputs, `corpus fetch` fetches them (skipping
  repositories that are gone) and CI caches them;
  `scripts/gen-corpus-manifest.sh` regenerates both files from a full
  corpus.

### Changed

- `moon -c` prints the coverage report; upstream 0.8.0's is always empty on
  Lua 5.1, because its line hook is a tail call.
