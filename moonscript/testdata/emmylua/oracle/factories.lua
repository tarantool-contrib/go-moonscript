-- The constructors' arguments of the classes of testdata/emmylua/modules
-- for the instance claims of TestOracle (internal/emmyoracle): by module
-- and class name, each a list of arguments ({n = 1} for one nil). A
-- class's required fields must be there for each instance.
return {
  edges = {
    Counter = { { 1 }, { n = 1 }, { false } },
    Child = { { "c" }, { n = 1 } },
  },
  greeter = {
    Bar = { {} },
    Foo = { { "x" }, { n = 1 } },
  },
  registry = {
    Entry = { { "k", 1 }, { n = 2 } },
    Tagged = { { "k", 1 }, { n = 2 } },
  },
  globals = {
    Logger = { {} },
  },
  ["shapes.base"] = {
    Shape = { { "s" }, { n = 1 } },
  },
  ["shapes.square"] = {
    Square = { { 2 }, { n = 1 } },
  },
}
