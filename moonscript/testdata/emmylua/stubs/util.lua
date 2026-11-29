---@meta

---@alias util.Sep string the separator of split

---@class util
local M = {}

--- Splits a string.
---@param s string
---@param sep? util.Sep
---@return string[]
function M.split(s, sep) end

---Two results, no names.
---@return integer
---@return string
function M.pair() end

---@param sep any
---@param ... any
---@return any ...
function M.join(sep, ...) end

---@deprecated use join
---@nodiscard
---@param a any
---@param b any
---@return any
function M.concat(a, b) end

---@type any
M.version = nil

---@param n integer
---@return integer
function M.double(n) end

M.nested = {}

---@param x any
---@return any
function M.nested.inner(x) end

return M
