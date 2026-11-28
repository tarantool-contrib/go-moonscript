-- Lua code using the stubs of shapes.base and shapes.square. The lines
-- marked "want:" must get that diagnostic, the others none.
local Shape = require("shapes.base")
local Square = require("shapes.square")

-- the constructor: the overload of the class object, typed by new's
-- written @param
local s = Shape("circle")
local none = Shape() -- want: missing-parameter
local sq = Square(3)
local tooMany = Square(3, 4) -- want: redundant-parameter

-- the result types of the constructors and of an inherited method
---@type Shape
local okShape = sq
---@type integer
local notInt = sq:describe() -- want: assign-type-mismatch
---@type string
local text = sq:describe(1)
local badArgs = sq:describe(1, 2) -- want: redundant-parameter
---@type number
local area = sq:area()
---@type Square
local scaled = sq:scale()

-- instances: the fields assigned in new, the methods, __class
local name = sq.name
local side = sq.side
local cls = sq.__class
local nope = sq.nope -- want: undefined-field

-- the class object: class variables, class functions, the machinery
local count = Shape.count
local made = Shape:create("square")
---@type Shape
local made2 = made
local unit = Shape.unit()
local base = Square.__base
local parent = Square.__parent
local className = Square.__name
local init = Square.__init

-- neither is claimed for the other
local fieldOnClass = Shape.name -- want: undefined-field
local countOnInstance = sq.count -- want: undefined-field
local baseOnInstance = sq.__base -- want: undefined-field

return {
    s, none, sq, tooMany, okShape, notInt, text, badArgs, area, scaled,
    name, side, cls, nope, count, made2, unit, base, parent, className, init,
    fieldOnClass, countOnInstance, baseOnInstance,
}
