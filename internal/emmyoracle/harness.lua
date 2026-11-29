-- The harness of package emmyoracle: loads a module on LuaJIT and checks
-- the claims of its stub (see claims.go).
--
--   luajit -joff harness.lua JOB
--
-- JOB is a Lua file returning {dir, module, claims, factories}: dir the
-- root of the compiled code (package.path), factories nil or a file
-- returning {[module] = {[__name] = {args, ...}}}, each args a list of the
-- constructor's arguments ({n = 1} for one nil).
--
-- Output, a line each: "CAL ok" or "CAL fail <what>" (the calibration of
-- the bytecode summary on this LuaJIT: on a failure nothing is checked,
-- exit 3); "LOAD ok" or "LOAD fail <error>"; then "<i> OK", "<i> FAIL
-- <what>" or "<i> SKIP <why>" for the i-th claim.

local jutil = require("jit.util")
local vmdef = require("jit.vmdef")
local bit = require("bit")
local getinfo, sethook = debug.getinfo, debug.sethook
local exit = os.exit
local pcall, rawget, rawequal, type, tostring, print, error = pcall, rawget, rawequal, type, tostring, print, error
local unpack, select, format = unpack, select, string.format

jit.off()

-- the summary of the return instructions of f's own prototype: the most
-- fixed values, whether one returns all the values of a call or of ...,
-- and the instructions
local function summary(f)
  local fixed, open, list = 0, false, {}
  local info = jutil.funcinfo(f)
  if not info or not info.bytecodes then
    return nil
  end
  for pc = 1, info.bytecodes - 1 do
    local ins = jutil.funcbc(f, pc)
    if not ins then
      break
    end
    local op = bit.band(ins, 0xff)
    local name = vmdef.bcnames:sub(op * 6 + 1, op * 6 + 6):gsub(" ", "")
    local d = bit.rshift(ins, 16)
    local n, o
    if name == "RET0" then
      n, o = 0, false
    elseif name == "RET1" then
      n, o = 1, false
    elseif name == "RET" then
      n, o = d - 1, false
    elseif name == "RETM" then
      n, o = d, true
    elseif name == "CALLT" or name == "CALLMT" then
      n, o = 0, true
    end
    if n then
      if n > fixed then
        fixed = n
      end
      open = open or o
      list[#list + 1] = format("%d:%s:%d%s", pc, name, n, o and "+" or "")
    end
  end
  return fixed, open, table.concat(list, " ")
end

-- calibration: known prototypes and their summaries
do
  local function g()
    return 1, 2
  end
  local o = {
    m = function()
      return 1
    end,
  }
  local cases = {
    { "none", function() end, 0, false },
    { "one", function() return 1 end, 1, false },
    { "two", function() return 1, 2 end, 2, false },
    { "branch", function(x) if x then return 1, 2, 3 end return 1 end, 3, false },
    { "tail call", function() return g() end, 0, true },
    { "one and a call", function() return 1, g() end, 1, true },
    { "parens", function() return (g()) end, 1, false },
    { "vararg", function(...) return ... end, 0, true },
    { "two and vararg", function(...) return 1, 2, ... end, 2, true },
    { "nil", function() return nil end, 1, false },
    { "closure", function() return function() return 1, 2, 3 end end, 1, false },
    { "method tail", function() return o:m() end, 0, true },
    { "CALLMT", function(...) return g(...) end, 0, true },
    { "mixed", function(x) if x then return 1, 2, 3 else return 1, g() end end, 3, true },
  }
  for _, c in ipairs(cases) do
    local fixed, open = summary(c[2])
    if fixed ~= c[3] or open ~= c[4] then
      print(format("CAL fail %s: (%s, %s), want (%d, %s)", c[1], tostring(fixed), tostring(open), c[3], tostring(c[4])))
      exit(3)
    end
  end
  local i = getinfo(function(_, ...) end, "Su")
  if i.what ~= "Lua" or i.nparams ~= 1 or i.isvararg ~= true then
    print("CAL fail getinfo of function(x, ...)")
    exit(3)
  end
  if getinfo(print, "S").what ~= "C" then
    print("CAL fail getinfo of print")
    exit(3)
  end
  print("CAL ok")
end

local job = dofile(arg[1])
local factories = job.factories and dofile(job.factories)[job.module] or {}

-- the module's environment: no C module, no FFI, no io, os nor debug
package.path = job.dir .. "/?.lua;" .. job.dir .. "/?/init.lua"
package.cpath = ""
package.loadlib = nil
package.loaders[3], package.loaders[4] = nil, nil
package.preload.ffi = function()
  error("ffi is not available", 2)
end
package.loaded.ffi = nil
_G.io, _G.os, _G.debug = nil, nil, nil

-- the globals the claims are about, before the module loads
local before = {}
for _, c in ipairs(job.claims) do
  if c.root == "G" then
    before[c.path[1]] = rawget(_G, c.path[1]) ~= nil
  end
end

-- limited: f(...) with at most n instructions
local function limited(n, f, ...)
  sethook(function()
    error("instruction limit", 2)
  end, "", n)
  local r = { pcall(f, ...) }
  sethook()
  return unpack(r, 1, table.maxn(r))
end

-- the module's value: what its chunk returns, as the loader of require
-- runs it
local loader = package.loaders[2](job.module)
if type(loader) ~= "function" then
  print("LOAD fail " .. tostring(loader):gsub("\n", " "))
  return
end
local ok, mod = limited(1e7, loader, job.module)
if not ok then
  print("LOAD fail " .. tostring(mod):gsub("\n", " "))
  return
end
if mod ~= nil then
  package.loaded[job.module] = mod
end
print("LOAD ok")

local function resolve(root, path)
  local v
  local i = 1
  if root == "ret" then
    v = mod
  else
    v = rawget(_G, path[1])
    i = 2
  end
  for j = i, #path do
    if type(v) ~= "table" then
      return nil
    end
    v = rawget(v, path[j])
  end
  return v
end

local checks = {}

function checks.func(c, v)
  if type(v) ~= "function" then
    return "FAIL", "a " .. type(v)
  end
  local info = getinfo(v, "Su")
  if info.what ~= "Lua" then
    return "SKIP", "not a Lua function"
  end
  if info.nparams ~= c.params or info.isvararg ~= c.vararg then
    return "FAIL", format("parameters (%d, %s), stub (%d, %s)", info.nparams, tostring(info.isvararg), c.params, tostring(c.vararg))
  end
  if c.rets then
    local fixed, open, list = summary(v)
    if fixed == nil then
      return "SKIP", "no bytecode"
    end
    if fixed ~= c.fixed or open ~= c.more then
      return "FAIL", format("results (%d, %s), stub (%d, %s): %s", fixed, tostring(open), c.fixed, tostring(c.more), list)
    end
  end
  return "OK"
end

function checks.table(_, v)
  if type(v) ~= "table" then
    return "FAIL", "a " .. type(v)
  end
  return "OK"
end

function checks.string(_, v)
  if type(v) ~= "string" then
    return "FAIL", "a " .. type(v)
  end
  return "OK"
end

function checks.present(_, v)
  if v == nil then
    return "FAIL", "nil"
  end
  return "OK"
end

function checks.same(c, v)
  if not rawequal(v, resolve(c.other_root, c.other_path)) then
    return "FAIL", "another value"
  end
  return "OK"
end

function checks.instance(c, v)
  if type(v) ~= "table" then
    return "FAIL", "the class object is a " .. type(v)
  end
  local name = rawget(v, "__name")
  local made = factories[name]
  if not made then
    return "SKIP", "no factory"
  end
  local failures, built = {}, 0
  for n, args in ipairs(made) do
    local ok, inst = limited(1e6, v, unpack(args, 1, args.n or #args))
    if ok then
      built = built + 1
      for _, k in ipairs(c.fields) do
        local found, got = pcall(function()
          return inst[k]
        end)
        if not found or got == nil then
          failures[#failures + 1] = format("factory %d: no %s", n, k)
        end
      end
    end
  end
  if #failures > 0 then
    return "FAIL", table.concat(failures, "; ")
  end
  if built == 0 then
    return "SKIP", "no factory built an instance"
  end
  return "OK"
end

for i, c in ipairs(job.claims) do
  local status, what
  if c.root == "G" and before[c.path[1]] then
    status, what = "SKIP", "the environment has the global"
  else
    status, what = checks[c.kind](c, resolve(c.root, c.path))
  end
  print(format("%d %s%s", i, status, what and " " .. what:gsub("\n", " ") or ""))
end
