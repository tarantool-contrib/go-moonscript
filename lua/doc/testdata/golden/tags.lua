-- Every tag of emmylua-analyzer-rust 0.25.1, with its variants.

---@class Point
---@class (partial) string
---@class (exact, key) Map<K, V: string>: table<K, V>, Base the map
---@class (constructor) Obj : Base
---@interface Shape
---@enum Color
---@enum (key) Mode : string
---@enum Level
---| A # first
---| "b"
---| 3
---@alias Name string
---@alias (file) Pair<T> [T, T] a pair
---@alias Dir
---| "up"   # going up
---| "down" # going down
---|+ "left"
---|> "right"
local tags = {}

---@field x integer the x
---@field y? number
---@field private z string
---@field protected [string] boolean
---@field public ["key"] integer
---@field package [1] string
---@field (partial) w integer
---@field box.cfg.log_level? integer dotted names are names
---@field on_push fun(self: Point, x: integer): boolean
function tags.f() end

---@type string
---@type string, integer the description
---@param a integer first
---@param b? string second
---@param ... any the rest
---@param c ?string LuaLS's optional marker after the space
---@return integer
---@return string name, boolean ok
---@return string The formatted key name.
---@return_overload true, integer
---@return_overload false, string
---@return_cast x string
---@return_cast self +string else -nil
---@generic T
---@generic K, V: table, const C extends string = "x", R...
---@overload fun(a: string): string
---@overload async fun()
function tags.g(a, b, ...) end

---@cast x string
---@cast x +string, -nil
---@cast self.a.b +?
---@cast x -?
---@as string
---@see tags.f
---@see https://example.com/a#b more
---@source "path/to/file.lua"
---@source path/to/file.lua:12
---@schema schema.json
---@diagnostic disable
---@diagnostic disable-next-line: undefined-global, need-check-nil
---@diagnostic disable-line: unused
---@diagnostic enable: unused trailing text is skipped
---@version 5.1
---@version > 5.1, JIT
---@version < Lua 5.4, Lua JIT
---@operator add(Point): Point
---@operator unm: Point
---@operator call(integer, string): boolean
---@operator len
---@meta
---@meta box
---@module "a.b.c"
---@mapping newName
---@namespace A.B
---@using A.B
---@language sql
---@deprecated use tags.f
---@nodiscard the result is needed
---@async
---@readonly
---@private
---@protected
---@public
---@package
---@internal
---@[deprecated]
---@[lsp_optimization("skip_table_fields_check"), index_alias]
---@[constructor("new", "Base", true, 1, 0x10, 1.5e3, nil, ...)]
local x = tags

-- Tags emmylua does not know are kept, with their text: no error.

---@vararg string
---@since 1.10
---@tparam string name
---@function box.cfg
--- @param spaced integer a space between "---" and "@"
---  @return integer two spaces
local y = f--[[@<integer, string>]](x)
