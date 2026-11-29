local Shape = require("shapes.base")
---@class Square.Class: Shape.Class
---@overload fun(side: number): Square
---@field __name string
---@field __base Square
---@field __parent Shape.Class
---@field __init fun(self: Square, side: number)
---@field __inherited? fun(self: Square.Class, child: table)
local Square
do
  ---@type Square.Class
  local _class_0
  local _parent_0 = Shape
  ---@class Square: Shape
  ---@field side? any
  ---@field __class Square.Class
  local _base_0 = {
    ---@return number
    ---@param self Square
    area = function(self)
      return self.side * self.side
    end,
    ---@param k? number
    ---@return Square
    ---@param self Square
    scale = function(self, k)
      if k == nil then
        k = 2
      end
      self.side = self.side * k
      return self
    end
  }
  _base_0.__index = _base_0
  setmetatable(_base_0, _parent_0.__base)
  _class_0 = setmetatable({
    ---@param side number
    ---@param self Square
    __init = function(self, side)
      _class_0.__parent.__init(self, "square")
      self.side = side
    end,
    __base = _base_0,
    __name = "Square",
    __parent = _parent_0
  }, {
    __index = function(cls, name)
      local val = rawget(_base_0, name)
      if val == nil then
        local parent = rawget(cls, "__parent")
        if parent then
          return parent[name]
        end
      else
        return val
      end
    end,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Square.Class]]
  _base_0.__class = _class_0
  if _parent_0.__inherited then
    _parent_0.__inherited(_parent_0, _class_0)
  end
  Square = _class_0
  return _class_0
end
