---@alias util.Sep string the separator of split

local split
--- Splits a string.
---@param s string
---@param sep? util.Sep
---@return string[]
split = function(s, sep)
  if sep == nil then
    sep = ","
  end
  local _accum_0 = { }
  local _len_0 = 1
  for x in s:gmatch("[^" .. tostring(sep) .. "]+") do
    _accum_0[_len_0] = x
    _len_0 = _len_0 + 1
  end
  return _accum_0
end
local pair
---Two results, no names.
---@return integer
---@return string
pair = function()
  return 1, "one"
end
local join
---@param sep any
---@param ... any
---@return any ...
join = function(sep, ...)
  return table.concat({
    ...
  }, sep)
end
---@deprecated use join
local concat
---@nodiscard
---@param a any
---@param b any
---@return any
concat = function(a, b)
  return a .. b
end
return {
  split = split,
  pair = pair,
  join = join,
  concat = concat,
  version = "1.0",
  ---@param n integer
  ---@return integer
  double = function(n)
    return n * 2
  end,
  nested = {
    ---@param x any
    ---@return any
    inner = function(x)
      return x
    end
  }
}
