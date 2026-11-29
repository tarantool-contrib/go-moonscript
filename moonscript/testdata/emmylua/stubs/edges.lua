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

---@class Wrapped
---@field __class Wrapped.Class
local Wrapped = {}

---@param cls any
function Wrapped:__inherited(cls) end

---@class Wrapped.Class
---@overload fun(): Wrapped
---@field __name string
---@field __base Wrapped
---@field __init fun(self: Wrapped)
---@field __inherited? fun(self: Wrapped.Class, child: table)
local WrappedClass = {}

---@class Child: Wrapped
---@field name? any
---@field __class Child.Class
local Child = {}

---@class Child.Class: Wrapped.Class
---@overload fun(name: any): Child
---@field __name string
---@field __base Child
---@field __parent Wrapped.Class
---@field __init function
---@field __inherited? fun(self: Child.Class, child: table)
local ChildClass = {}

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

---@return any
---@return any ...
function M.two() end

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

M.wa = {}

---@return any
function M.wa.f() end

M.wb = {}

---@type any
M.wb.f = nil

---@param s string
---@return any ...
function M.upper(s) end

M.Counter = CounterClass

M.Child = ChildClass

return M
