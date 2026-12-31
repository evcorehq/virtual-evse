# 0026. The CSMS signs the certificates of a fleet

- Status: Accepted
- Date: 2026-12-31

Adds a second way to the station CA of
[ADR 0023](0023-certificates-of-a-station.md).

## Context

With a station CA somebody must install that CA on every CSMS, and register each
station with its serial number and organization name. OCPP has a way without a
CA to install: the CSMS asks a station for a certificate request and signs it
(use case A02), and then moves the station to security profile 3 (A05).

A station may not start this by itself. In A02 the CSMS asks. A03, where the
station asks, is for a certificate that is about to expire, and in OCPP 1.6 it
needs profile 3 already.

## Decision

1. **An Octane adapter is the operator.** Its control contract already registers
   a station and makes the CSMS send any command. A CSMS with an adapter needs
   nothing new, and vevse knows no CSMS.
2. **The server calls the adapter**, station by station, before the sessions. So
   a fleet from any client can use it.
3. **A station starts with profile 2** and a random password of its own.
4. **The station is the witness.** vevse reads each answer in the OCPP messages
   of the station. At the end the CSMS asks the station for its security
   profile, and only 3 passes: a station that cannot connect with profile 3 goes
   back to 2.
5. **With OCPP 2.0.1 and 2.1 the connection with profile 3 gets slot 2**, and
   slot 1 stays as the second choice. After a failure the station comes back,
   and its messages are there to read.

## Alternatives

- **Upload the certificates, or a CA, to the CSMS.** Neither the evcore engine
  nor CitrineOS has a call that changes which CA it trusts for its stations.
- **An option that skips the check of the certificate.** That breaks A00.FR.403
  to A00.FR.405 and A00.FR.407. Security profile 1 is there for tests without
  certificates.

## Consequences

- CitrineOS v2.1.0 cannot do this with OCPP 1.6: it has no handler for
  SignCertificate. There the station CA stays the way.
- The references are the evcore engine, CitrineOS and Codetics OCPP. Where
  CitrineOS and Codetics OCPP differ, CitrineOS is right in what its
  certification covers, and the specification decides the rest.
- A CSMS cannot always reach a station right after its first boot. So a request
  that finds no station is sent again for 30 seconds, and then fails.
- The enrolment of a station takes 10 to 30 seconds.
- A run that starts again registers the stations again, because its stations
  have new folders and so no certificate. A CSMS must allow the way back to
  profile 2 in a registration.
