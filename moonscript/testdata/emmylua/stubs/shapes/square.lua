---@meta

---@class Square: Shape
---@field side? any
---@field __class Square.Class
local Square = {}

---@return number
function Square:area() end

---@param k? number
---@return Square
function Square:scale(k) end

---@class Square.Class: Shape.Class
---@overload fun(side: number): Square
---@field __name string
---@field __base Square
---@field __parent Shape.Class
---@field __inherited? fun(self: Square.Class, child: table)
local SquareClass = {}

---@param side number
---@param self Square
function SquareClass.__init(self, side) end

return SquareClass
