---@class Bar.Class
---@overload fun(): Bar
---@field __name string
---@field __base Bar
---@field __init fun(self: Bar)
---@field __inherited? fun(self: Bar.Class, child: table)
local Bar
do
  ---@type Bar.Class
  local _class_0
  ---@class Bar
  ---@field __class Bar.Class
  local _base_0 = {
    ---@param self Bar
    ---@return any
    hello = function(self)
      return "hello"
    end
  }
  _base_0.__index = _base_0
  _class_0 = setmetatable({
    __init = function() end,
    __base = _base_0,
    __name = "Bar"
  }, {
    __index = _base_0,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Bar.Class]]
  _base_0.__class = _class_0
  Bar = _class_0
end
---@class Foo.Class: Bar.Class
---@overload fun(name: any): Foo
---@field count any
---@field __name string
---@field __base Foo
---@field __parent Bar.Class
---@field __init fun(self: Foo, name: any)
---@field __inherited? fun(self: Foo.Class, child: table)
local Foo
do
  ---@type Foo.Class
  local _class_0
  local _parent_0 = Bar
  ---@class Foo: Bar
  ---@field name? any
  ---@field __class Foo.Class
  local _base_0 = {
    ---@param self Foo
    ---@param whom any
    ---@return any
    greet = function(self, whom)
      return "hi " .. whom
    end
  }
  _base_0.__index = _base_0
  setmetatable(_base_0, _parent_0.__base)
  _class_0 = setmetatable({
    ---@param self Foo
    ---@param name any
    __init = function(self, name)
      self.name = name
    end,
    __base = _base_0,
    __name = "Foo",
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
  }) --[[@as Foo.Class]]
  _base_0.__class = _class_0
  local self = _class_0
  self.count = 0
  if _parent_0.__inherited then
    _parent_0.__inherited(_parent_0, _class_0)
  end
  Foo = _class_0
end
return Foo
