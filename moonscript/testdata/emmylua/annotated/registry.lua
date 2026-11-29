---@class Entry.Class
---@overload fun(key: any, value: any): Entry
---@field __name string
---@field __base Entry
---@field __init fun(self: Entry, key: any, value: any)
---@field __inherited? fun(self: Entry.Class, child: table)
local Entry
do
  ---@type Entry.Class
  local _class_0
  ---@class Entry
  ---@field key? any
  ---@field value? any
  ---@field __class Entry.Class
  local _base_0 = {
    ---@param self Entry
    ---@return any
    get = function(self)
      return self.value
    end
  }
  _base_0.__index = _base_0
  _class_0 = setmetatable({
    ---@param self Entry
    ---@param key any
    ---@param value any
    __init = function(self, key, value)
      self.key, self.value = key, value
    end,
    __base = _base_0,
    __name = "Entry"
  }, {
    __index = _base_0,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Entry.Class]]
  _base_0.__class = _class_0
  Entry = _class_0
end
---@class Tagged.Class: Entry.Class
---@overload fun(key: any, value: any): Tagged
---@field __name string
---@field __base Tagged
---@field __parent Entry.Class
---@field __init fun(self: Tagged, key: any, value: any)
---@field __inherited? fun(self: Tagged.Class, child: table)
local Tagged
do
  ---@type Tagged.Class
  local _class_0
  local _parent_0 = Entry
  ---@class Tagged: Entry
  ---@field tag_name? any
  ---@field __class Tagged.Class
  local _base_0 = {
    ---@param self Tagged
    ---@param t any
    ---@return any
    tag = function(self, t)
      self.tag_name = t
      return self
    end
  }
  _base_0.__index = _base_0
  setmetatable(_base_0, _parent_0.__base)
  _class_0 = setmetatable({
    __init = function(self, ...)
      return _class_0.__parent.__init(self, ...)
    end,
    __base = _base_0,
    __name = "Tagged",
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
  }) --[[@as Tagged.Class]]
  _base_0.__class = _class_0
  if _parent_0.__inherited then
    _parent_0.__inherited(_parent_0, _class_0)
  end
  Tagged = _class_0
end
local M = { }
M.entries = { }
---@param key string
---@return Entry
---@param value any
M.add = function(key, value)
  local e = Entry(key, value)
  M.entries[key] = e
  return e
end
M.Entry = Entry
M.Tagged = Tagged
return M
