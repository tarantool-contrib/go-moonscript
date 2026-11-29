---@meta

---@class Logger
---@field __class Logger.Class
local Logger_ = {}

---@param msg string
---@return any ...
function Logger_:log(msg) end

---@class Logger.Class
---@overload fun(): Logger
---@field __name string
---@field __base Logger
---@field __init fun(self: Logger)
---@field __inherited? fun(self: Logger.Class, child: table)
Logger = {}

---@type any
VERSION = nil

---@param whom string
---@return any
function greet(whom) end
