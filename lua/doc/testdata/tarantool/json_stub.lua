-- Lines 82-100 of tarantool/tarantool#13829 third_party/lua-cjson/json_stub.lua at pull request 13829, BSD-2-Clause (see LICENSE):
-- aliases whose types go on with "&" on the next line.

---of options to update the configuration:
---
---```lua
---json.cfg{encode_max_depth = 128}
---```
---@class json.cfg_object: json.cfg_options
---@operator call(json.cfg_options): void

---@alias json.encode_fn (fun(lua_value: any): string)
---    & (fun(lua_value: any, configuration: json.cfg_options): string)
---@alias json.decode_fn (fun(string: string): any)
---    & (fun(string: string, configuration: json.cfg_options): any)

---@class json.serializer
---@field encode json.encode_fn Convert a Lua object to a JSON string.
---@field decode json.decode_fn Convert a JSON string to a Lua object.
---@field new fun(): json.serializer Create a new JSON serializer.
---@field cfg json.cfg_object Set values that affect encoding and decoding.
---@field NULL any A value comparable to Lua's `nil`.
local json = {}
