// Package doc reads EmmyLua doc comments ("---@param x integer") as
// emmylua-analyzer-rust 0.25.1 reads them, the version Tarantool's CI
// pins: their grouping into blocks, the node each block documents, every
// tag, the type expressions, and the errors, split as emmylua splits them
// into syntax-error and doc-syntax-error. It is syntax only: no name is
// resolved, no type checked. go-moonscript patch.
//
//	chunk, err := parse.ParseChunk(src, "m.lua", parse.Options{Dialect: parse.LuaJIT, Tokens: true})
//	info := doc.Parse(chunk)
//	for _, b := range info.Of(stmt) { ... } // the blocks documenting a node
//	for _, e := range info.Errors { ... }   // the errors, with their spans
//	t, errs := doc.ParseType("table<string, fun(): integer?>")
//
// Nothing else in the fork imports the package: code that does not call
// it pays nothing. Parse reads the tokens of the chunk
// (parse.Options.Tokens); ParseTokens reads them without a tree, for a
// source the parser refuses (blocks without owners); ParseBlock parses
// one block from the spans of its comments, which is how another front
// end (MoonScript's) can use the package.
//
// # Blocks
//
// The lexer and the parser are ports of emmylua's
// (crates/emmylua_parser/src/lexer/lua_doc_lexer.rs,
// parser/lua_doc_parser.rs, grammar/doc), with their states and their
// token names; their functions keep emmylua's names. As in emmylua:
//
//   - Comments on consecutive lines are one Block, whatever they hold
//     (text, tags, long comments); a blank line ends a block, so does
//     code. A comment after code on its line is a block of its own.
//   - A line is a tag if it starts with "---", spaces or tabs and "@"
//     ("---@tag", "--- @tag"); "--[[@tag ...]]" and "--[==[@..." are tags
//     too (the inline "--[[@as T]]"). "--@tag" and "----@tag" are text.
//   - Every other line is description: Block.Descs, and the description of
//     a tag (TagBase.Desc) for the text after the tag on its line and the
//     lines after it, up to the next tag. A description that starts on a
//     line after its tag (after a type ending its line) is no tag's: it
//     is in Block.Descs, as emmylua's analyzer does not take it either.
//     Block.Description is emmylua's description of the block. Texts are
//     emmylua's (see Description); a code fence is no special text: a
//     "---@" line in a fence is a tag, a "---|" line text, "-----" and
//     "---- d094" text, as in emmylua.
//   - A "---|" line is a member of a union (MultiLineUnionType) where a
//     type starts: after the name of @alias, the name of @param, the
//     type of an @enum ("---| A # desc", "---|+", "---|>" too). Anywhere
//     else, after a finished type, the line is skipped; after a line of
//     text it is text (a Markdown table).
//
// # Owners
//
// Block.Owner is the node of the tree the block documents, found as
// emmylua's LuaComment.get_owner finds it:
//
//   - inline: the node before the block on its line, over white space,
//     "," and ";" ("local x = 1 ---@type integer"; "a = 1, ---@type T" in
//     a table documents the field a = 1), or the node holding the block if
//     one of its own tokens comes first ("{ ---@type T" documents the
//     table). Not if the block is the first thing of a block of code
//     ("then ---@type T").
//   - else attached: the node right after the block, with at most one
//     line break between them ("---@class A" above "local A = {}"); none
//     after a blank line, another block or the end of a block of code.
//
// A block of code takes the comments after its opening token and before
// its closing one. The nodes are those of package ast, the statements,
// expressions, fields of tables, parameter lists and function names:
// emmylua's tree has other nodes for a few things (see Deviations).
// Info.Of(node) returns the blocks of a node (at most one of each kind),
// Info.At(offset) the block at an offset. Block.AsExpr is, for a block
// with @as, the expression it casts: the innermost one holding the token
// before the block (analyze_as).
//
// # Tags
//
// Every tag of emmylua 0.25.1 is a type of its own: ClassTag (@class,
// @interface: flags "(partial, exact, key, constructor, ...)", generic
// parameters, supers), EnumTag (with "---|" fields), AliasTag, FieldTag
// (visibility, a name or "[K]", "[1]", "["k"]" keys, "?"), TypeTag,
// ParamTag, ReturnTag (a name after each type), ReturnOverloadTag,
// ReturnCastTag, GenericTag, OverloadTag, CastTag ("name.field" and
// "+T", "-T", "+?", "-?"), AsTag, SeeTag, SourceTag, SchemaTag,
// DiagnosticTag, VersionTag, OperatorTag, NameTag (@module with its
// string, @meta, @mapping, @namespace, @using, @language), AttributeTag
// ("---@[attr(args), ...]"), CallGenericTag ("f--[[@<T>]](x)"), and
// SimpleTag for the tags whose argument is their description: @deprecated,
// @nodiscard, @async, @readonly, @private, @protected, @public,
// @package, @internal, and any tag emmylua does not know (@vararg,
// @since: SimpleTag.Unknown), which is not an error. Tags hold the
// spans of their parts; a tag with an error keeps what it read before
// it (TagBase.Err).
//
// # Types
//
// The grammar of types (grammar/doc/types.rs), into the Type nodes of
// types.go: names (with ".", "-" and "*" in them: "box.space",
// "ffi.cdata*", "need-check-nil"), literals (strings, integers, true,
// false), templates ("`T`"), "T?", "T[]", "T[K]", "Name<A, B>", unions,
// intersections, "in", "+", "-", "keyof T", "-1", "T...", "...T",
// "fun<T>(a?: T, ...: U): R" with every form of returns (": A, B",
// ": (A, B)", ": name: T", ": ..."), "async fun" and "new fun" (after
// "extends" only, as in emmylua), tables "{a?: T, [K]: V}", tuples "[A,
// B]", mapped types "{ [K in T as N]?: V }", conditionals "C extends T and
// A or B" with "infer", and parentheses (no node of their own, as in
// emmylua). "|" binds loosest, then "&", "in", "+" and "-", then "keyof"
// and "-"; "?" and "..." apply to the whole type before them: "A|B?" is
// "(A|B)?". FormatType prints a type with its structure in parentheses.
//
// A type goes on over the next "---" lines: the lexer reads a line break
// and the "---" of the next line (not "---@" nor "---|") as white space
// while it reads a type, so a type ends where its grammar ends, on
// whatever line. An open bracket or a trailing operator goes on to the
// next line ("fun(", "A |"); a finished type goes on if the next line
// starts with what can follow it: "&" ("---   & B"), "[", "<", "?",
// "..."; a word on the next line ends it and starts a description. A
// next line starting with "|" ("---|", "---   | B") ends it: that is a
// "---|" line.
//
// # Errors
//
// Each tag is parsed alone: an error ends it, the rest of its line is
// skipped (emmylua's bump_to_end), and the next "---@" starts afresh; a
// type that went on to the next line may take that line with it, as in
// emmylua. Error.Kind is SyntaxError for a token the grammar expected
// ("expected TkRightParen, but get TkColon") and for a bad escape in a
// string ("\x", "\u{...}"), DocSyntaxError for the rest ("expect type",
// "binary operator not followed by type"): emmylua's codes syntax-error
// and doc-syntax-error. The messages, their token names and their spans
// are emmylua's, also where emmylua reports one error twice.
//
// # Deviations from emmylua
//
//   - Owners: emmylua's tree has nodes for the names of a local statement,
//     of parameters and of for loops, and for parentheses; package ast
//     has none. A block after such a name ("local a, ---@type T\n b") is
//     the statement's or the parameter list's; one after a "(" of a
//     parenthesized expression the expression's.
//   - Spans: a node of a type built on a parenthesized one starts at the
//     "(" ("(A|B)[]"); emmylua's starts at A.
//   - Types are nested at most 200 deep ("type nested too deeply");
//     emmylua overflows its stack.
//   - A source that is not UTF-8: emmylua does not read it; here an
//     invalid byte is one character that is no letter. A NUL byte ends the
//     reading of its comment, as in emmylua, but a long comment does not
//     hang.
//   - "..." in the arguments of an attribute, "---@[a(...)]", outside a
//     vararg function is no error (emmylua's syntax checker reports it).
//
// # Testing
//
// The tests compare the errors with emmylua_check's syntax-error and
// doc-syntax-error diagnostics (code, position, message) over the
// Tarantool annotation corpus, mutations of it and generated
// annotations; the classes, fields, parameter descriptions and return
// names with what emmylua_doc_cli dumps; and the owners with the types
// emmylua gives the members of generated modules (oracle_test.go,
// mutate_test.go, gen_test.go, decls_test.go, binding_test.go, which
// need the docker image emmylua-oracle:0.25.1 and LUADOC_ORACLE=1). The
// corpus test (LUADOC_CORPUS) parses every annotation of the corpus:
// the only errors are the malformed annotations of testdata/corpus-errors.txt.
package doc
