-- shapes.square: a subclass of another module's class
Shape = require "shapes.base"

class Square extends Shape
  ---@param side number
  new: (side) =>
    super "square"
    @side = side

  ---@return number
  area: => @side * @side

  ---@param k? number
  ---@return Square
  scale: (k = 2) =>
    @side *= k
    @
