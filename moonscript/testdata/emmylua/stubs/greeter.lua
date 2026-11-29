---@meta

---@class Bar
---@field __class Bar.Class
local Bar = {}

---@return any
function Bar:hello() end

---@class Bar.Class
---@overload fun(): Bar
---@field __name string
---@field __base Bar
---@field __init fun(self: Bar)
---@field __inherited? fun(self: Bar.Class, child: table)
local BarClass = {}

---@class Foo: Bar
---@field name? any
---@field __class Foo.Class
local Foo = {}

---@param whom any
---@return any
function Foo:greet(whom) end

---@class Foo.Class: Bar.Class
---@overload fun(name: any): Foo
---@field count any
---@field __name string
---@field __base Foo
---@field __parent Bar.Class
---@field __inherited? fun(self: Foo.Class, child: table)
local FooClass = {}

---@param self Foo
---@param name any
function FooClass.__init(self, name) end

return FooClass
