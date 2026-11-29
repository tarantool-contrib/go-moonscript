---@meta

---@class Hello
---@field test? any
---@field world? any
---@field __class Hello.Class
local Hello = {}

---@return any ...
function Hello:hello() end

---@return any
function Hello:__tostring() end

---@class Hello.Class
---@overload fun(test: any, world: any): Hello
---@field __name string
---@field __base Hello
---@field __inherited? fun(self: Hello.Class, child: table)
local HelloClass = {}

---@param self Hello
---@param test any
---@param world any
function HelloClass.__init(self, test, world) end

---@class Simple
---@field __class Simple.Class
local Simple = {}

---@return any ...
function Simple:cool() end

---@class Simple.Class
---@overload fun(): Simple
---@field __name string
---@field __base Simple
---@field __init fun(self: Simple)
---@field __inherited? fun(self: Simple.Class, child: table)
local SimpleClass = {}

---@class Yikes: Simple
---@field __class Yikes.Class
local Yikes = {}

---@class Yikes.Class: Simple.Class
---@overload fun(): Yikes
---@field __name string
---@field __base Yikes
---@field __parent Simple.Class
---@field __inherited? fun(self: Yikes.Class, child: table)
local YikesClass = {}

---@param self Yikes
function YikesClass.__init(self) end

---@class Hi
---@field __class Hi.Class
local Hi = {}

---@param num any
---@return any ...
function Hi:cool(num) end

---@class Hi.Class
---@overload fun(arg: any): Hi
---@field __name string
---@field __base Hi
---@field __inherited? fun(self: Hi.Class, child: table)
local HiClass = {}

---@param self Hi
---@param arg any
function HiClass.__init(self, arg) end

---@class Simple_2: Hi
---@field __class Simple_2.Class
local Simple_ = {}

---@return any ...
function Simple_:cool() end

---@class Simple_2.Class: Hi.Class
---@overload fun(): Simple_2
---@field __name string
---@field __base Simple_2
---@field __parent Hi.Class
---@field __inherited? fun(self: Simple_2.Class, child: table)
local SimpleClass_ = {}

---@param self Simple_2
function SimpleClass_.__init(self) end

---@class Okay
---@field something any
---@field __class Okay.Class
local Okay = {}

---@class Okay.Class
---@overload fun(): Okay
---@field __name string
---@field __base Okay
---@field __init fun(self: Okay)
---@field __inherited? fun(self: Okay.Class, child: table)
local OkayClass = {}

---@class Biggie: Okay
---@field __class Biggie.Class
local Biggie = {}

---@return any ...
function Biggie:something() end

---@class Biggie.Class: Okay.Class
---@overload fun(): Biggie
---@field __name string
---@field __base Biggie
---@field __parent Okay.Class
---@field __init fun(self: Biggie)
---@field __inherited? fun(self: Biggie.Class, child: table)
local BiggieClass = {}

---@class Yeah
---@field __class Yeah.Class
local Yeah = {}

---@return any ...
function Yeah:okay() end

---@class Yeah.Class
---@overload fun(): Yeah
---@field __name string
---@field __base Yeah
---@field __init fun(self: Yeah)
---@field __inherited? fun(self: Yeah.Class, child: table)
local YeahClass = {}

---@class What
---@field __class What.Class
local What = {}

---@return any ...
function What:something() end

---@class What.Class
---@overload fun(): What
---@field __name string
---@field __base What
---@field __init fun(self: What)
---@field __inherited? fun(self: What.Class, child: table)
local WhatClass = {}

---@class Hello_2: What
---@field val any
---@field __class Hello_2.Class
local Hello_ = {}

---@return any
function Hello_:something() end

---@class Hello_2.Class: What.Class
---@overload fun(): Hello_2
---@field __name string
---@field __base Hello_2
---@field __parent What.Class
---@field __init fun(self: Hello_2)
---@field __inherited? fun(self: Hello_2.Class, child: table)
local HelloClass_ = {}

---@class CoolSuper
---@field __class CoolSuper.Class
local CoolSuper = {}

---@return any
function CoolSuper:hi() end

---@class CoolSuper.Class
---@overload fun(): CoolSuper
---@field __name string
---@field __base CoolSuper
---@field __init fun(self: CoolSuper)
---@field __inherited? fun(self: CoolSuper.Class, child: table)
local CoolSuperClass = {}

---@class ClassMan
---@field __class ClassMan.Class
local ClassMan = {}

function ClassMan:blue() end

function ClassMan:green() end

---@class ClassMan.Class
---@overload fun(): ClassMan
---@field yeah any
---@field hello any
---@field world any
---@field __name string
---@field __base ClassMan
---@field __init fun(self: ClassMan)
---@field __inherited? fun(self: ClassMan.Class, child: table)
local ClassManClass = {}

function ClassManClass:red() end

---@class Whacko
---@field __class Whacko.Class
local Whacko = {}

---@class Whacko.Class
---@overload fun(): Whacko
---@field another any
---@field __name string
---@field __base Whacko
---@field __init fun(self: Whacko)
---@field __inherited? fun(self: Whacko.Class, child: table)
local WhackoClass = {}

---@class D
---@field __class D.Class
local D = {}

---@class D.Class
---@overload fun(): D
---@field __name string
---@field __base D
---@field __init fun(self: D)
---@field __inherited? fun(self: D.Class, child: table)
local DClass = {}

---@class Class
---@field __class Class.Class
local Class = {}

---@class Class.Class
---@overload fun(): Class
---@field __name string
---@field __base Class
---@field __init fun(self: Class)
---@field __inherited? fun(self: Class.Class, child: table)
local ClassClass = {}

---@class Something: World
---@field __class Something.Class
local Something_ = {}

---@class Something.Class: World.Class
---@overload fun(...: any): Something
---@field __name string
---@field __base Something
---@field __parent World.Class
---@field __init fun(self: Something, ...: any)
---@field __inherited? fun(self: Something.Class, child: table)
local SomethingClass = {}

---@class a
---@field __class a.Class
local a = {}

---@class a.Class
---@overload fun(): a
---@field __name string
---@field __base a
---@field __init fun(self: a)
---@field __inherited? fun(self: a.Class, child: table)
local aClass = {}

---@class Something_2
---@field __class Something_2.Class
local Something__ = {}

---@class Something_2.Class
---@overload fun(): Something_2
---@field __name string
---@field __base Something_2
---@field __init fun(self: Something_2)
---@field __inherited? fun(self: Something_2.Class, child: table)
local SomethingClass_ = {}

---@class Something_3: Hello_2
---@field __class Something_3.Class
local Something___ = {}

---@class Something_3.Class: Hello_2.Class
---@overload fun(): Something_3
---@field __name string
---@field __base Something_3
---@field __parent Hello_2.Class
---@field __init fun(self: Something_3)
---@field __inherited? fun(self: Something_3.Class, child: table)
local SomethingClass__ = {}

---@class d: World
---@field __class d.Class
local d = {}

---@class d.Class: World.Class
---@overload fun(...: any): d
---@field __name string
---@field __base d
---@field __parent World.Class
---@field __init fun(self: d, ...: any)
---@field __inherited? fun(self: d.Class, child: table)
local dClass = {}

---@class Something_4
---@field __class Something_4.Class
local Something____ = {}

---@class Something_4.Class
---@overload fun(): Something_4
---@field __name string
---@field __base Something_4
---@field __init fun(self: Something_4)
---@field __inherited? fun(self: Something_4.Class, child: table)
local SomethingClass___ = {}

---@class Something_5
---@field __class Something_5.Class
local Something_____ = {}

---@class Something_5.Class
---@overload fun(): Something_5
---@field __name string
---@field __base Something_5
---@field __inherited? fun(self: Something_5.Class, child: table)
Something = {}

---@param self Something_5
function Something.__init(self) end

---@class X
---@field __class X.Class
local X_ = {}

---@class X.Class
---@overload fun(): X
---@field __name string
---@field __base X
---@field __init fun(self: X)
---@field __inherited? fun(self: X.Class, child: table)
X = {}

---@class Cool: Thing
---@field __class Cool.Class
local Cool_ = {}

---@return any
function Cool_:dang() end

---@class Cool.Class: Thing.Class
---@overload fun(...: any): Cool
---@field __name string
---@field __base Cool
---@field __parent Thing.Class
---@field __init fun(self: Cool, ...: any)
---@field __inherited? fun(self: Cool.Class, child: table)
Cool = {}

---@class Whack: Thing
---@field dang? any
---@field __class Whack.Class
local Whack_ = {}

---@class Whack.Class: Thing.Class
---@overload fun(...: any): Whack
---@field __name string
---@field __base Whack
---@field __parent Thing.Class
---@field __init fun(self: Whack, ...: any)
---@field __inherited? fun(self: Whack.Class, child: table)
Whack = {}

---@class LocalHoist
---@field __class LocalHoist.Class
local LocalHoist_ = {}

---@return any
function LocalHoist_:get_thing() end

---@param v any
function LocalHoist_:set_thing(v) end

---@class LocalHoist.Class
---@overload fun(): LocalHoist
---@field __name string
---@field __base LocalHoist
---@field __init fun(self: LocalHoist)
---@field __inherited? fun(self: LocalHoist.Class, child: table)
LocalHoist = {}

---@class LocalHoistExtends: LocalHoist
---@field __class LocalHoistExtends.Class
local LocalHoistExtends_ = {}

---@return any
function LocalHoistExtends_:get_class() end

---@class LocalHoistExtends.Class: LocalHoist.Class
---@overload fun(): LocalHoistExtends
---@field __name string
---@field __base LocalHoistExtends
---@field __parent LocalHoist.Class
---@field __init fun(self: LocalHoistExtends)
---@field __inherited? fun(self: LocalHoistExtends.Class, child: table)
LocalHoistExtends = {}

---@class Wowha: Thing
---@field __class Wowha.Class
local Wowha_ = {}

---@class Wowha.Class: Thing.Class
---@overload fun(...: any): Wowha
---@field zone? any
---@field __name string
---@field __base Wowha
---@field __parent Thing.Class
---@field __init fun(self: Wowha, ...: any)
---@field __inherited? fun(self: Wowha.Class, child: table)
Wowha = {}

---@return any
function Wowha.butt() end
