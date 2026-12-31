# testcert

```go
import "github.com/evcorehq/virtual-evse/internal/testcert"
```

Only this module can import this package.

Package testcert makes certificates for the tests of this module.

## Reference

| Name | What it is |
| --- | --- |
| [`Plain`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert#Plain) | Plain changes nothing. |
| [`CA`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert#CA) | CA is a certificate authority with its key. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert#New) | New returns a self-signed authority with an ECDSA key. |
| [`WithKey`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert#WithKey) | WithKey returns an authority with this key, signed by parent. |
| [`Owner`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert#Owner) | Owner is the organizationName of every certificate. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testcert).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
