---
title: virtual-evse or Octane?
description: Two tools that test a CSMS. When to use which.
sidebar_position: 7
---

Both play the charging station, and both test your CSMS. They answer different
questions.

- **virtual-evse** asks: does my CSMS work with a real charger?
- **[Octane](https://evcorehq.github.io/octane/)** asks: does my CSMS follow the
  specification?

| | virtual-evse | Octane |
| --- | --- | --- |
| Who writes the messages | EVerest, a real charging stack | The story, message by message |
| You describe | What the driver and the car do | What is sent, and what must come back |
| Verdict | Each session is completed or not | Each answer passes or fails, with the section of OCPP |
| Exact content of a message | Not in your hands: EVerest writes it | You write it |
| Many stations, load | Up to 100 on one machine | Not its job |
| Network loss, power cut | Yes, with the queue and the retries of a real station | Only what a story scripts |
| Needs | Docker | One program |

## Choose

| You want to | Use |
| --- | --- |
| See your CSMS handle a full charge | virtual-evse |
| Know what happens after 10 minutes offline | virtual-evse |
| Fill a screen or a dashboard with stations that live | virtual-evse |
| Load a CSMS with 100 stations | virtual-evse |
| Check that an answer has the right status | Octane |
| Send a message with exact fields | Octane |
| Compare several CSMSs against OCPP | Octane |

Many teams need both: Octane for each message, and virtual-evse for the whole
charge.

## Neither is a certification

Only the [Open Charge Alliance](https://openchargealliance.org/) certifies OCPP
products. EVerest behaves as EVerest does. When it and the specification differ,
the specification is right.
