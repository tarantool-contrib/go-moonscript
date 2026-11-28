-- Which node each block documents: the statement right below it (one
-- line break at most), or the node before it on its line.

---@class M
local M = {}

---@type integer

M.after_blank = 1 -- a blank line: no owner

---@type string
M.attached = "s"
M.inline = 1 ---@type integer
M.inline2 = 1; ---@type integer after ";"

---@type integer
-- a text line goes with the block
M.with_text = 1

-- a text line, then a blank line, then a block of its own

---@type integer
M.second = 1

local t = { ---@type T after "{" documents the table
    a = 1, ---@type A1 after "," documents a = 1
    ---@type B1
    b = 2,
    c = 3 ---@type C1
    ,
    d = --[[@type D1]] 4,
    e = { f = 1 }, ---@type E1
}

f(a, ---@type X1
  b)

---@param x integer
local function g(x)
    ---@type integer
    local y = x
    if y then ---@type boolean after "then": the next statement
        y = 2
        ---@type integer before "end": nothing
    elseif y == 2 then
        ---@cast y integer
        y = 3 ---@type integer
    else
        y = 4
    end
    do ---@cast y string
        return y
    end
end

---@return integer
function M.m() return 1 end

---@return integer
M.n = function() return 1 end

---@param a integer
local h = function(a) return a end

local x = g(1) --[[@as integer]]
local x2 = M.attached --[[@as string]]
local x3 = (g(1)) --[[@as integer]]
local x4 = t.a --[[@as integer]] + 1
local x5 = { 1 } --[[@as integer[] ]]
local x6 = M:m() --[[@as integer]]
local x7 = f(x --[[@as string]], 2)

---@type integer
--[[@as string]]
local x8 = x

return M -- the end
---@type integer
