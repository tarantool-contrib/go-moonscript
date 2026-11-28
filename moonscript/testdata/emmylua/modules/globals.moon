-- globals: what export declares

export VERSION = "2"

---@param whom string
export greet = (whom) -> "hi " .. whom

export class Logger
  ---@param msg string
  log: (msg) => print msg

nil
