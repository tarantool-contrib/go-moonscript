---@meta

---@class Counter
---@field count? any
---@field limit? any
---@field tick any
---@field __class Counter.Class
local Counter = {}

---@return any
function Counter:get() end

---@class Counter.Class
---@overload fun(start: any): Counter
---@field __name string
---@field __base Counter
---@field __inherited? fun(self: Counter.Class, child: table)
local CounterClass = {}

---@param self Counter
---@param start any
function CounterClass.__init(self, start) end

---@class edges
local M = {}

---@param x integer
---@param self any
---@return any
function M.method(self, x) end

---@return any
---@return any
function M.pair() end

---@return any ...
function M.forward() end

---@param x any
---@param y any
---@return any
function M.a(x, y) end

---@param x any
---@return any
function M.b(x) end

---@param x any
---@param y any
---@return any
function M.f(x, y) end

---@param s string
---@return any ...
function M.upper(s) end

M.Counter = CounterClass

return M
