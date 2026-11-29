---@class Shape.Class
---@overload fun(name: string): Shape
---@field count any
---@field create fun(self: Shape.Class, name: string): Shape
---@field unit fun(): any
---@field __name string
---@field __base Shape
---@field __init fun(self: Shape, name: string)
---@field __inherited? fun(self: Shape.Class, child: table)
local Shape
do
  ---@type Shape.Class
  local _class_0
  ---A shape with a name.
  ---@class Shape
  ---@field name? any
  ---@field renamed? any
  ---@field __class Shape.Class
  local _base_0 = {
    ---@return number
    ---@param self Shape
    area = function(self)
      return 0
    end,
    ---Describes the shape.
    ---@param precision? integer digits after the point
    ---@return string
    ---@param self Shape
    describe = function(self, precision)
      if precision == nil then
        precision = 2
      end
      return string.format("%s: %." .. tostring(precision) .. "f", self.name, self:area())
    end,
    ---@param self Shape
    ---@param name any
    rename = function(self, name)
      self.name = name
      self.renamed = true
    end
  }
  _base_0.__index = _base_0
  _class_0 = setmetatable({
    ---@param name string the shape's name
    ---@param self Shape
    __init = function(self, name)
      self.name = name
      self.__class.count = self.__class.count + 1
    end,
    __base = _base_0,
    __name = "Shape"
  }, {
    __index = _base_0,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Shape.Class]]
  _base_0.__class = _class_0
  local self = _class_0
  self.count = 0
  ---@param name string
  ---@return Shape
  ---@param self Shape.Class
  self.create = function(self, name)
    return self(name)
  end
  ---@return any
  self.unit = function()
    return 1
  end
  Shape = _class_0
end
return Shape
