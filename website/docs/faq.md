---
title: Questions and answers
description: Short answers about virtual-evse.
sidebar_position: 9
---

## Does it work with my CSMS?

Yes, if it speaks OCPP-J 1.6, 2.0.1 or 2.1 over WebSocket. The CI of the project
runs it against CitrineOS and the evcore engine.

## Can an AI agent use it?

Yes, any agent that can run shell commands. There is no MCP server: the `vevse`
command does everything, with JSON output and exit codes. See
[AI agents and other programs](./guides/ai-agents.md).

## Can I do everything in the TUI and in the CLI?

Yes. Both start fleets and single stations, run a script on one of them, and show
their messages and session events. Only the filter of the station list has no
command: in the CLI you name the stations.

## Can my CSMS control the station?

Yes. EVerest answers the commands of your CSMS, such as a remote start or a
charging profile. See [OCPP
messages](./reference/ocpp-messages.md#commands-of-your-csms).

## Do I need hardware?

No. The car, the cable, the card reader and the power board are simulated.

## Does it run on a Mac or on Windows?

On a Mac, yes, also with Apple silicon: the image exists for `arm64`. The tests
of `vevse` pass on Windows too, but nobody has tried the stations there yet.

## Does it simulate DC charging or ISO 15118?

Yes, DC charging up to 350 kW, with a car that talks to the charger over DIN SPEC
70121 or ISO 15118-2. See the [types of charger](./guides/charger-types.mdx). A card
starts the charge. Plug & Charge and ISO 15118-20 are not there yet. The
[roadmap](https://github.com/evcorehq/virtual-evse/blob/main/docs/roadmap.md)
shows what comes next.

## Can I test TLS and client certificates?

Yes, with security profiles 2 and 3, for one station and for a fleet. See
[security profiles](./guides/connect-your-csms.mdx#security-profiles).

## Can I run more than 100 stations?

Not in one fleet. Run a second server on another machine.

## Can I use it in a closed-source product?

Yes. The licence is
[MIT](https://github.com/evcorehq/virtual-evse/blob/main/LICENSE). The image
also holds EVerest, with the Apache 2.0 licence, and Mosquitto, with its own.

## Does it send data to anyone?

No. The stations talk to your CSMS only. Docker downloads the image from
`ghcr.io`. This website has no analytics and no cookies.

## Does it prove that my CSMS follows OCPP?

No. It shows that your CSMS works with a real charging stack. For the
specification, use [Octane](./virtual-evse-or-octane.md).
