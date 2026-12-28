# sessioncheck

```sh
go install github.com/evcorehq/virtual-evse/internal/cmd/sessioncheck@latest
```

Command sessioncheck checks the OCPP session in a station's OCPP message log
folder (render.OCPPLogDir). It waits until every wanted step passes or the
timeout ends, prints one line per step, and exits 0 when all passed, 1 when one
did not, and 2 on a usage error.

```text
go run ./internal/cmd/sessioncheck \
    [-ocpp version] [-want steps] [-timeout d] <log-dir>
```

rig/session.sh uses it; it is not part of the public API.

This package is part of [`virtual-evse`](../../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
