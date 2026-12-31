---
title: AI agents and other programs
description: Let an AI agent, a script or a program of your own drive the stations with the vevse commands.
sidebar_position: 8
---

An AI agent can test your CSMS with virtual-evse. It needs a shell and the
`vevse` command, and nothing else. There is no MCP server: every operation
of the [terminal interface](./terminal-interface.mdx) is a command, and there are
more.

The same is true for a shell script, a test suite or a program of your own.

## Why the command line works for programs

- **Every command answers and ends**, apart from `serve`, `tui`, `messages` and
  `events`, which go on until you stop them.
- **`--output json`** gives one JSON object on each line, or one JSON value for
  the whole answer.
- **The exit code** says what happened.
- **Errors** go to the standard error output, on one line that starts with
  `vevse:`.
- **`--help`** explains each command, so an agent can find its own way.
- **Nothing asks a question.** No command waits for an answer from the keyboard.

| Exit code | Meaning |
| --- | --- |
| 0 | It worked |
| 1 | The server refused it, or the work failed: a script stopped, a session failed |
| 2 | The command line is wrong |
| 3 | No server answers, or the server has another API version |

## Tell your agent about it

Start the server yourself, or let the agent do it. Then give the agent these
instructions, for example in the `AGENTS.md` of your CSMS:

```text title="AGENTS.md"
## Test charging sessions with virtual-evse

`vevse` drives virtual charging stations that connect to our CSMS over OCPP.
You decide what happens in the physical world. The station decides which OCPP
messages it sends.

- Use the CSMS of the test environment only.
- `vevse --help` and `vevse COMMAND --help` explain every command.
- Add `--output json` to every command, and check the exit code.
- `vevse fleet list --config FLEET.yml --output json` prints the stations and the
  cards that the CSMS must know. Create them first.
- `messages` and `events` do not end. Run them in the background, write to a
  file, and stop them when you are done.
- Do not use `vevse tui`. It is for people.
- Read the OCPP messages before you say that a test passed.
```

Then ask in your own words: "Check that our CSMS closes the transaction when the
car leaves while the station is offline."

## An example: the car leaves while the station is offline

These are the commands for that question, with their real output. `jq` reads the
JSON. With version 0.4.0 and earlier, the station needs `--relay` from its
[first start](./network-and-faults.mdx#the-network-breaks).

```bash
vevse station start --profile examples/station.json --relay --output json
vevse messages --station cp001 --output json > messages.jsonl &

cat > offline.txt <<'END'
plug-in
token
wait-for ChargingStarted 60s
network-down
unplug
wait-for SessionFinished 30s
network-up
END

vevse run offline.txt --station cp001 --id AABBCCDD --output json
```

```json
{"line":1,"station":"cp001","step":"plug-in"}
{"line":2,"station":"cp001","step":"token"}
{"line":3,"station":"cp001","step":"wait-for ChargingStarted 1m0s"}
{"line":4,"station":"cp001","step":"network-down"}
{"line":5,"station":"cp001","step":"unplug"}
{"line":6,"station":"cp001","step":"wait-for SessionFinished 30s"}
{"line":7,"station":"cp001","step":"network-up"}
{"action":"ran offline.txt on","result":"ok","station":"cp001"}
```

The script ended well, but that says nothing about the CSMS yet. The messages do.
The station needs some seconds to connect again, so wait for the message first:

```bash
for _ in $(seq 60); do grep -q StopTransaction messages.jsonl && break; sleep 1; done

jq -ce 'select(.message[2] == "StopTransaction")
  | {arrived: .time, ended: .message[3].timestamp, reason: .message[3].reason}' messages.jsonl
```

```json
{"arrived":"2026-12-31T07:44:09.619Z","ended":"2026-12-31T07:44:05.420Z","reason":"EVDisconnected"}
```

With `-e`, `jq` ends with exit code 4 when no such message came within the minute.

The message arrived when the network was back, with the earlier time at which
the car left. Now the agent can look in the CSMS, and check that the transaction
ended at that earlier time.

Each line of `messages` has the time, the direction (`sent` is `true` for a
message of the station) and the OCPP message itself.

## Watch while the agent works

The server takes many clients at the same time. When the agent runs a fleet,
open `vevse tui` in your own terminal: you see the same stations, and you can
step in.

`vevse tui` shows fleets only. For a station that the agent started alone, use
`vevse messages`.

## A program in Go, or in another language

The commands are clients of a [gRPC API](../reference/grpc-api.md). A program
that runs for a long time can call it directly.
