-- registry: M = {}, fields set one by one, a class of the module

class Entry
  new: (@key, @value) =>
  get: => @value

class Tagged extends Entry
  tag: (t) =>
    @tag_name = t
    @

M = {}
M.entries = {}

---@param key string
---@return Entry
M.add = (key, value) ->
  e = Entry key, value
  M.entries[key] = e
  e

M.Entry = Entry
M.Tagged = Tagged
M
