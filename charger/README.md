# charger

```go
import "github.com/evcorehq/virtual-evse/charger"
```

Package charger has the ready-made types of charger: a home wall box, a post at
the street, a depot of a vehicle fleet and others. A [Type] says what the
hardware of a station is, in the words of the profile package.

The types are typical ones and copy no product. This package does no I/O.

## Example

```go
kind, err := charger.Find("home-7kw")
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(kind.About)
fmt.Println(kind.ConnectorType, kind.MaxCurrentA, "A", kind.Phases, "phase")
fmt.Println(kind.PowerW(), "W")
```

Output:

```text
Wall box at home, one phase
cType2 32 A 1 phase
7360 W
```

## Reference

| Name | What it is |
| --- | --- |
| [`Names`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#Names) | Names returns the name of every type, in the order of All. |
| [`Type`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#Type) | Type is a type of charger. |
| [`All`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#All) | All returns every type, from the home to the depot. |
| [`Find`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#Find) | Find returns the type of a name. |
| [`ErrUnknown`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#ErrUnknown) | ErrUnknown is the error that Find wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Type]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/charger#Type
