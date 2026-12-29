# ocpplog

```go
import "github.com/evcorehq/virtual-evse/internal/ocpplog"
```

Only this module can import this package.

Package ocpplog reads the OCPP message log that EVerest writes for a station
(OCPPmulti MessageLogPath, format "log"; see render.OCPPLogDir) and checks the
OCPP 1.6, 2.0.1 or 2.1 session in it.

The log is EVerest's record of the frames it sent and received, so the checks
see the station's side of the connection: what the CSMS answered.

## Reference

| Name | What it is |
| --- | --- |
| [`Steps`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Steps) | Steps returns the steps of a full session of an OCPP version, in order. |
| [`Exchange`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Exchange) | Exchange is one request of the station and its answer. |
| [`Exchanges`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Exchanges) | Exchanges pairs the requests of a station with their answers, message by message. |
| [`NewExchanges`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#NewExchanges) | NewExchanges returns an empty pairing for a station that speaks version. |
| [`Frame`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Frame) | Frame is one OCPP-J message in the log. |
| [`Parse`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Parse) | Parse reads the log of a station that speaks version, and returns its frames in order. |
| [`Kind`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Kind) | Kind is what a Message is. |
| [`KindOther`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#KindOther) | KindOther is a message that no check needs, such as a SEND. |
| [`KindCall`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#KindCall) | KindCall is a request. |
| [`KindResult`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#KindResult) | KindResult is the answer to a request. |
| [`KindError`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#KindError) | KindError is the refusal of a request. |
| [`KindResultError`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#KindResultError) | KindResultError is the refusal of an answer (OCPP 2.1 only). |
| [`Message`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Message) | Message is an OCPP-J message of one of the versions. |
| [`Named`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Named) | Named is a message in the words of a person who reads it. |
| [`Names`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Names) | Names finds the action of every message of a station: an answer does not carry it. |
| [`NewNames`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#NewNames) | NewNames returns a Names that has seen no message of a station that speaks version. |
| [`Phase`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Phase) | Phase is what an Exchange means for a transaction. |
| [`PhaseNone`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#PhaseNone) | PhaseNone is an exchange that starts, refuses or ends none. |
| [`PhaseStarted`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#PhaseStarted) | PhaseStarted is the start of a transaction. |
| [`PhaseStartRefused`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#PhaseStartRefused) | PhaseStartRefused is a token that the CSMS refused at the start. |
| [`PhaseRefused`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#PhaseRefused) | PhaseRefused is a token that the CSMS refused after the start. |
| [`PhaseEnded`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#PhaseEnded) | PhaseEnded is the end of a transaction. |
| [`Result`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Result) | Result is the outcome of one step. |
| [`Check`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#Check) | Check returns the result of each step in the frames of a station that speaks version. |
| [`StepBoot`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepBoot) | The steps of an OCPP 1.6 session, in order. |
| [`StepAuthorize`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepAuthorize) | The steps of an OCPP 1.6 session, in order. |
| [`StepStart`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepStart) | The steps of an OCPP 1.6 session, in order. |
| [`StepMeter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepMeter) | The steps of an OCPP 1.6 session, in order. |
| [`StepStop`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepStop) | The steps of an OCPP 1.6 session, in order. |
| [`StepStarted`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepStarted) | The steps of an OCPP 2.0.1 or 2.1 session that OCPP 1.6 does not have. |
| [`StepEnded`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepEnded) | The steps of an OCPP 2.0.1 or 2.1 session that OCPP 1.6 does not have. |
| [`ActionTransactionEvent`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#ActionTransactionEvent) | ActionTransactionEvent is the action that reports a transaction in OCPP 2.0.1 and 2.1. |
| [`StepUpdated`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#StepUpdated) | StepUpdated is a TransactionEventRequest during the transaction. |
| [`ErrMalformed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#ErrMalformed) | ErrMalformed is the error Parse wraps when a frame in the log is not an OCPP-J message of the version of the station. |
| [`ErrVersion`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog#ErrVersion) | ErrVersion is returned for an OCPP version whose session no check knows. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/ocpplog).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
