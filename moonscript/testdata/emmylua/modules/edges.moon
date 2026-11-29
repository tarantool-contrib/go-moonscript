-- edges: what the compiled code does where a stub once claimed otherwise

-- a fat arrow outside a class takes self
---@param x integer
method = (x) => x

-- a call last returns all its values
pair = -> return 1, 2
forward = -> pair!

-- a, b = b, a swaps them
a = (x) -> x
b = (x, y) -> y
a, b = b, a

-- a do block assigns the outer local
f = (x) -> x
do
  f = (x, y) -> y

M = {:method, :pair, :forward, :a, :b, :f}

---@param s string
M["upper"] = (s) -> s\upper!

-- a field new assigns on every path, one it may not assign, one that
-- hides a method
class Counter
  new: (start) =>
    @count = start
    @limit = 10 if start
    @tick = 0
  tick: => @count += 1
  get: => @count

M.Counter = Counter
M
