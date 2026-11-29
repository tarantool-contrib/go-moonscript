VERSION = "2"
---@param whom string
---@return any
greet = function(whom)
  return "hi " .. whom
end
---@class Logger.Class
---@overload fun(): Logger
---@field __name string
---@field __base Logger
---@field __init fun(self: Logger)
---@field __inherited? fun(self: Logger.Class, child: table)

do
  ---@type Logger.Class
  local _class_0
  ---@class Logger
  ---@field __class Logger.Class
  local _base_0 = {
    ---@param msg string
    ---@param self Logger
    ---@return any ...
    log = function(self, msg)
      return print(msg)
    end
  }
  _base_0.__index = _base_0
  _class_0 = setmetatable({
    __init = function() end,
    __base = _base_0,
    __name = "Logger"
  }, {
    __index = _base_0,
    __call = function(cls, ...)
      local _self_0 = setmetatable({}, _base_0)
      cls.__init(_self_0, ...)
      return _self_0
    end
  }) --[[@as Logger.Class]]
  _base_0.__class = _class_0
  Logger = _class_0
end
return nil
