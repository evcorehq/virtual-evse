# ADR 0024: The TUI and the CLI have the same operations

- **Status:** Accepted
- **Date:** 2026-12-31

Adds to [ADR 0013](0013-user-surfaces.md).

## Context

ADR 0013 says that every action of the TUI is also a CLI command. It does not
ask for the reverse, and the TUI knew fleets only. For a single station, another
EVSE, a script on one station or the session events, a user had to leave the
screen.

## Decision

- Every operation on a station or a fleet is in both. A new command gets a key
  in the TUI in the same pull request, and a new key gets a command.
- `TestParity` in `cmd/vevse` holds the list of commands and their keys. It fails
  for a command without a key. Only `vevse serve` and `vevse tui` have none,
  because they start a program.
- The forms of the TUI are made from the flags of the commands. A new flag shows
  up in the form, with the same name, default and checks.

## Alternatives

- **A list in the documentation.** Nothing fails when it is out of date.
- **Commands typed in the TUI.** The user must know them, and then the shell is
  the better place.

## Consequences

- The TUI needs every station of the server, so the API has `ListStations`, and
  the CLI has `vevse station list`.
- What only shapes the screen, such as the filter or the zoom, has no command.
- A script that the TUI runs on a single station ends when the user quits, as
  `vevse run` ends with its process.
