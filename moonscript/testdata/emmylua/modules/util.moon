-- util: a table of functions

---@alias util.Sep string the separator of split

--- Splits a string.
---@param s string
---@param sep? util.Sep
---@return string[]
split = (s, sep = ",") -> [x for x in s\gmatch "[^#{sep}]+"]

---Two results, no names.
---@return integer
---@return string
pair = -> 1, "one"

join = (sep, ...) -> table.concat {...}, sep

---@deprecated use join
---@nodiscard
concat = (a, b) -> a .. b

{
  :split
  :pair
  :join
  :concat
  version: "1.0"
  ---@param n integer
  ---@return integer
  double: (n) -> n * 2
  nested: {
    inner: (x) -> x
  }
}
