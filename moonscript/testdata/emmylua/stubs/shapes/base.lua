---@meta

---A shape with a name.
---@class Shape
---@field name? any
---@field renamed? any
---@field __class Shape.Class
local Shape = {}

---@return number
function Shape:area() end

---Describes the shape.
---@param precision? integer digits after the point
---@return string
function Shape:describe(precision) end

---@param name any
function Shape:rename(name) end

---@class Shape.Class
---@overload fun(name: string): Shape
---@field count any
---@field __name string
---@field __base Shape
---@field __inherited? fun(self: Shape.Class, child: table)
local ShapeClass = {}

---@param name string the shape's name
---@param self Shape
function ShapeClass.__init(self, name) end

---@param name string
---@return Shape
function ShapeClass:create(name) end

---@return any
function ShapeClass.unit() end

return ShapeClass
