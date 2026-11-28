-- Lines 1-34 of tarantool/tarantool-vscode tarantool-annotations/Library/box/space.lua at 137696b, BSD-2-Clause (see LICENSE):
-- a generic class, an index signature, an alias of a table type over
-- several lines (a legacy annotation pack).

---@meta

---@class box.space<T, U>
---@field id integer Ordinal space number. Spaces can be referenced by either name or number
---@field name string name of the space
---@field enabled boolean Whether or not this space is enabled. The value is false if the space has no index.
---@field engine string
---@field is_sync boolean
---@field is_local boolean
---@field temporary boolean
---@field field_count integer (Default: 0) The required field count for all tuples in this space
---@field index table<integer | string, box.index> kv and list of indexes of space
local space_methods = {}

---# Builtin `box.space` submodule.
---
---**CRUD operations** in Tarantool are implemented by the `box.space` submodule.
---
---It has the data-manipulation functions `select`, `insert`, `replace`, `update`, `upsert`, `delete`, ``get``, `put`. It also has members, such as id, and whether or not a space is enabled.
---
---@class box.spaces
---@field [string] box.space<any, any>
box.space = {}

---@alias box.space._user_tuple [integer, integer, string, 'user' | 'role', ffi.cdata* | nil, ffi.cdata* | nil, integer | nil]
---@alias box.space._user_info {
---    id: integer,
---    creator: integer,
---    name: string,
---    type: 'user' | 'role',
---    auth?: ffi.cdata*,
---    auth_history?: ffi.cdata*,
---    owner?: integer,
---}
