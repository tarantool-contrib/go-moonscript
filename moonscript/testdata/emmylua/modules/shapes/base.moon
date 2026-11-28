-- shapes.base: a class with written annotations

---A shape with a name.
---@class Shape
class Shape
  @count: 0

  ---@param name string the shape's name
  new: (name) =>
    @name = name
    @@count += 1

  ---@return number
  area: => 0

  ---Describes the shape.
  ---@param precision? integer digits after the point
  ---@return string
  describe: (precision = 2) =>
    string.format "%s: %.#{precision}f", @name, @area!

  rename: (name) =>
    @name = name
    @renamed = true

  ---@param name string
  ---@return Shape
  @create: (name) => @ name

  @unit: -> 1

Shape
