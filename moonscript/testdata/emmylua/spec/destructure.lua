---@meta

---@class Point
---@field __class Point.Class
local Point = {}

---@class Point.Class
---@overload fun(arg1: any): Point
---@field __name string
---@field __base Point
---@field __inherited? fun(self: Point.Class, child: table)
local PointClass = {}

---@param self Point
---@param arg1 any
function PointClass.__init(self, arg1) end
