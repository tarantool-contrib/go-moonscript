---@meta

---@class One
---@field __class One.Class
local One = {}

---@class One.Class
---@overload fun(): One
---@field __name string
---@field __base One
---@field __init fun(self: One)
---@field __inherited? fun(self: One.Class, child: table)
local OneClass = {}

---@class Two
---@field __class Two.Class
local Two = {}

---@class Two.Class
---@overload fun(): Two
---@field __name string
---@field __base Two
---@field __init fun(self: Two)
---@field __inherited? fun(self: Two.Class, child: table)
local TwoClass = {}
