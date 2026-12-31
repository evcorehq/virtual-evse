# fault

```go
import "github.com/evcorehq/virtual-evse/fault"
```

Package fault names the faults that the hardware of a station can have, and
builds the MQTT messages that raise and clear them in EVerest.

EVerest then reports a fault to the CSMS as its OCPP version says: with a
StatusNotification in OCPP 1.6, and with a NotifyEvent and a StatusNotification
in 2.0.1 and 2.1. A fault that stops the station also interrupts the charge,
until it is cleared.

The simulated power board (YetiSimulator) raises the faults of the board and of
the power meter itself. It knows those of the connector lock too, but does not
raise them. For these, the messages are the ones that the board would send to
the other modules of EVerest (ADR 0025, docs/upstream.md).

This package does no I/O: the station package sends the [Command] values.

## Example

```go
const evse = 1

cmd, err := fault.Raise(evse, fault.EmergencyStop, time.Time{})
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(cmd.Topic)
fmt.Println(string(cmd.Payload))
```

Output:

```text
everest_external/nodered/1/carsim/error
{"raise":"true","error_type":"MREC8EmergencyStop"}
```

## Reference

| Name | What it is |
| --- | --- |
| [`Command`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Command) | Command is one message to EVerest. |
| [`Clear`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Clear) | Clear returns the message that ends the fault. |
| [`Raise`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Raise) | Raise returns the message that gives an EVSE the fault. |
| [`Fault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Fault) | Fault is something that is wrong with the hardware of an EVSE. |
| [`All`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#All) | All returns every fault, those that a driver can cause first. |
| [`EmergencyStop`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#EmergencyStop) | The faults. |
| [`LockStuck`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#LockStuck) | The faults. |
| [`LockForced`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#LockForced) | The faults. |
| [`BrokenLatch`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#BrokenLatch) | The faults. |
| [`CutCable`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#CutCable) | The faults. |
| [`PartialInsertion`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#PartialInsertion) | The faults. |
| [`GroundFailure`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#GroundFailure) | The faults. |
| [`OverCurrent`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#OverCurrent) | The faults. |
| [`OverVoltage`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#OverVoltage) | The faults. |
| [`UnderVoltage`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#UnderVoltage) | The faults. |
| [`ConnectorVoltage`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#ConnectorVoltage) | The faults. |
| [`PowerLoss`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#PowerLoss) | The faults. |
| [`BrownOut`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#BrownOut) | The faults. |
| [`HighTemperature`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#HighTemperature) | The faults. |
| [`CableWarm`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#CableWarm) | The faults. |
| [`CableHot`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#CableHot) | The faults. |
| [`Contactor`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Contactor) | The faults. |
| [`Pilot`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Pilot) | The faults. |
| [`Proximity`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Proximity) | The faults. |
| [`VehicleMode`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#VehicleMode) | The faults. |
| [`PowerMeter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#PowerMeter) | The faults. |
| [`EnergyManagement`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#EnergyManagement) | The faults. |
| [`Tilt`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Tilt) | The faults. |
| [`Water`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Water) | The faults. |
| [`EnclosureOpen`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#EnclosureOpen) | The faults. |
| [`Permanent`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Permanent) | The faults. |
| [`ErrUnknown`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#ErrUnknown) | ErrUnknown is the error that Fault.Validate wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Command]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fault#Command
