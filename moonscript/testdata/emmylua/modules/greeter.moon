-- greeter: the example of the issue

class Bar
  hello: => "hello"

class Foo extends Bar
  @count: 0
  new: (name) => @name = name
  greet: (whom) => "hi " .. whom

Foo
