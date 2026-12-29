# ocppfile

```go
import "github.com/evcorehq/virtual-evse/internal/ocppfile"
```

Only this module can import this package.

Package ocppfile reads the text of the OCPP messages that EVerest logs for a
station (OCPPmulti MessageLogPath, format "log"; see render.OCPPLogDir). It
knows the layout of the log and nothing about OCPP: the package ocpplog reads
the messages.

## Reference

| Name | What it is |
| --- | --- |
| [`Follow`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#Follow) | Follow calls emit for each message of a run, from the first, and for each new one, until ctx ends or emit returns false. |
| [`List`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#List) | List returns the logs in dir, none when there is no dir. |
| [`Message`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#Message) | Message is one OCPP-J message in the log. |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#Run) | Run holds the logs of one run of a station, from its start to its stop. |
| [`NewRun`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#NewRun) | NewRun starts a run. |
| [`Splitter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#Splitter) | Splitter finds the messages in a log, line by line. |
| [`NewSplitter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile#NewSplitter) | NewSplitter returns a splitter at the start of a log. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocppfile).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
