local method
---@param x integer
---@param self any
---@return any
method = function(self, x)
  return x
end
local pair
---@return any
---@return any
pair = function()
  return 1, 2
end
local forward
---@return any ...
forward = function()
  return pair()
end
local a
---@param x any
---@return any
a = function(x)
  return x
end
local b
---@param x any
---@param y any
---@return any
b = function(x, y)
  return y
end
a, b = b, a
local f
---@param x any
---@return any
f = function(x)
  return x
end
do
  ---@param x any
  ---@param y any
  ---@return any
  f = function(x, y)
    return y
  end
end
local two
---@return any
---@return any ...
two = function()
  return 1, pair()
end
local M = {
  method = method,
  pair = pair,
  forward = forward,
  two = two,
  a = a,
  b = b,
  f = f
}
M.wa = {
  ---@return any
  f = function()
    return 1
  end
}
M.wb = {
  ---@return any
  f = function()
    return 2
  end
}
do
  local _with_0 = M.wa
  do
    local _with_1 = M.wb
    _with_1.f = 42
  end
end
---@param s string
---@return any ...
M["upper"] = function(s)
  return s:upper()
end
---@class Counter.Class
---@overload fun(start: any): Counter
---@field __name string
---@field __base Counter
---@field __init fun(self: Counter, start: any)
---@field __inherited? fun(self: Counter.Class, child: table)
local Counter
do
  ---@type Counter.Class
  local _class_0
  ---@class Counter
  ---@field count? any
  ---@field limit? any
  ---@field tick any
  ---@field __class Counter.Class
  local _base_0 = {
    ---@param self Counter
    tick = function(self)
      self.count = self.count + 1
    end,
    ---@param self Counter
    ---@return any
    get = function(self)
      return self.count
    end
  }
  _base_0.__index = _base_0
  _class_0 = setmetatable({
    ---@param self Counter
    ---@param start any
    __init = function(self, start)
      self.count = start
      if start then
        self.limit = 10
      end
      self.tick = 0
    end,
    __base = _base_0,
    __name = "Counter"
  }, {
    __index = _base_0,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Counter.Class]]
  _base_0.__class = _class_0
  Counter = _class_0
end
M.Counter = Counter
return M
