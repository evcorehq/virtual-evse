# control

```go
import "github.com/evcorehq/virtual-evse/internal/control"
```

Only this module can import this package.

Package control is a client of the Octane control contract, version 1: the HTTP
API of an adapter that does the steps of an operator in one CSMS. See
<https://evcorehq.github.io/octane/control-contract/v1/openapi.yaml>.

## Reference

| Name | What it is |
| --- | --- |
| [`Client`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/control#Client) | Client calls one adapter. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/control#New) | New returns a client of the adapter at the address, such as <http://localhost:8100>. |
| [`ErrInvalidAddress`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/control#ErrInvalidAddress) | ErrInvalidAddress is the error for an address that is not one of HTTP. |
| [`ErrRefused`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/control#ErrRefused) | ErrRefused is the error for each answer that is not a success. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/control).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
