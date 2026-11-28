-- Types over several "---" lines, "---|" lines, descriptions over
-- several lines, Markdown tables and code fences.

---@field bench fun(
---    fun: function,
---    ...: any
---): number
---@alias units {
---    second?: integer,
---    minute?: integer,
---}
---@type json.encode_options
---    & json.cfg_options
---@type A
---| B
---@type A |
--- B
---@param x A
---| B the type ends at the "---|" line: no union without a "---|" right
---  after the name
local multi = {}

---@param mode
---| "r" # read
---| "w" # write
---@param flags integer
---| 1 # the "---|" line after a finished type is skipped
---@enum E
---| A # a
---| B
---@alias Reader
---| fun(): string
---| { read: fun(): string } # an object
---| "x" | "y"
function multi.open(mode, flags) end

---Reads a file.
---
---The description goes on over several lines, with a list:
---  - one
---  - two
---
---| Lua value | MsgPack encoding |
---|-----------|------------------|
---| nil       | nil              |
---
---```lua
------ not a tag
---- d094
---@param path string
---```
---
---@param path string the path,
---    continued on the next line.
---@return string? data
---    the data, which is not the @return's description: it starts on
---    the next line
---@return string? err the error
---@nodiscard
function multi.read(path) end

---@deprecated
--- since 2.0
---@see multi.read
local old = multi.read

---@class long.desc
---A class with its description after the tag.
local long = {}

--[[
    A long comment is a description.
]]
--[==[@as string]==]
local v = old
