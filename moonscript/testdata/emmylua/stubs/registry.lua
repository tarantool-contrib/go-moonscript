---@meta

---@class Entry
---@field key? any
---@field value? any
---@field __class Entry.Class
local Entry = {}

---@return any
function Entry:get() end

---@class Entry.Class
---@overload fun(key: any, value: any): Entry
---@field __name string
---@field __base Entry
---@field __inherited? fun(self: Entry.Class, child: table)
local EntryClass = {}

---@param self Entry
---@param key any
---@param value any
function EntryClass.__init(self, key, value) end

---@class Tagged: Entry
---@field tag_name? any
---@field __class Tagged.Class
local Tagged = {}

---@param t any
---@return any
function Tagged:tag(t) end

---@class Tagged.Class: Entry.Class
---@overload fun(key: any, value: any): Tagged
---@field __name string
---@field __base Tagged
---@field __parent Entry.Class
---@field __init fun(self: Tagged, key: any, value: any)
---@field __inherited? fun(self: Tagged.Class, child: table)
local TaggedClass = {}

---@class registry
local M = {}

M.entries = {}

---@param key string
---@return Entry
---@param value any
function M.add(key, value) end

M.Entry = EntryClass

M.Tagged = TaggedClass

return M
