---@meta

---@class Pipeline
---@field __class Pipeline.Class
local Pipeline = {}

---@param ... any
---@return any ...
function Pipeline:add(...) end

---@class Pipeline.Class
---@overload fun(): Pipeline
---@field __name string
---@field __base Pipeline
---@field __init fun(self: Pipeline)
---@field __inherited? fun(self: Pipeline.Class, child: table)
local PipelineClass = {}

return PipelineClass
