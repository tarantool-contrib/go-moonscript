-- Lua code using the stubs of util, registry, greeter and globals. The
-- lines marked "want:" must get that diagnostic, the others none.
local util = require("util")
local registry = require("registry")
local Foo = require("greeter")
require("globals")

-- functions: parameters, optional ones (a default), varargs
---@type string[]
local parts = util.split("a,b")
local parts2 = util.split("a,b", ";")
local parts3 = util.split("a,b", ";", 1) -- want: redundant-parameter
local joined = util.join(",", "a", "b", "c")
---@type string
local notString = util.double(2) -- want: assign-type-mismatch
local missing = util.nope -- want: undefined-field

-- @return lines without names, an ordered list
local n, word = util.pair()
---@type integer
local okN = n
---@type string
local okWord = word
---@type integer
local badWord = word -- want: assign-type-mismatch

-- a deprecated, nodiscard function
local c = util.concat("a", "b") -- want: deprecated
util.concat("a", "b") -- want: deprecated, discard-returns

local inner = util.nested.inner(1)

-- a module table filled field by field
---@type Entry
local e = registry.add("k", 1)
local v = e:get()
local key = e.key
local t = registry.Tagged("k", 2):tag("x")
local tagName = t.tag_name
local te = registry.Entry("a", "b", "c") -- want: redundant-parameter

-- the issue's example
local foo = Foo("ann")
local hi = foo:greet("bob")
local hello = foo:hello()
local cnt = Foo.count
local fooName = foo.name
local wrong = foo:greet() -- the parameter is any: may be nil

-- exported globals
local version = VERSION
local greeting = greet("x")
local logger = Logger()
logger:log("x")
logger:log("x", "y") -- want: redundant-parameter

return {
    parts, parts2, parts3, joined, notString, missing, okN, okWord, badWord, c,
    inner, v, key, tagName, te, hi, hello, cnt, fooName, wrong, version, greeting,
}
