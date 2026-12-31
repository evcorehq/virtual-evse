# ADR 0013: One binary, four ways to use it

- **Status:** Accepted. The GitHub Action is superseded by
  [ADR 0020](0020-release-images-and-ci-jobs.md)
- **Date:** 2026-12-02

## Context

People and machines use virtual-evse in different ways: in a script, in a
terminal, in CI and in a browser. The project owner asked for a CLI first,
then a TUI, Docker, a GitHub Action and a very basic web page.

## Decision

Ship one Go binary, `vevse`. All surfaces call the same station API, so a
feature added once works everywhere.

| Surface | Command | Libraries | Use |
| --- | --- | --- | --- |
| CLI (first and most important) | `vevse <noun> <verb>`, for example `vevse evse plug-in --evse 1` | [cobra](https://github.com/spf13/cobra), the same as Octane, with [Fang](https://github.com/charmbracelet/fang) for the help | Scripts, CI, one command at a time |
| TUI | `vevse tui` | [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Huh](https://github.com/charmbracelet/huh), [Lip Gloss](https://github.com/charmbracelet/lipgloss) | Interactive use in a terminal |
| Web page | `vevse serve --http :8080` | [templ](https://templ.guide), [htmx](https://htmx.org), [Alpine.js](https://alpinejs.dev) | A very basic page: station state, buttons for physical events, recent OCPP frames |
| gRPC API | `vevse serve --grpc :50051` | gRPC | Octane and other programs ([ADR 0008](0008-octane-integration.md)) |

(On 2026-12-29 the web page is not built. It stays in the
[roadmap](../roadmap.md), phase 5.)

Rules for the CLI:

- Every action the TUI and the web page offer is also a CLI command. For the TUI
  the reverse is true too ([ADR 0024](0024-same-operations-in-tui-and-cli.md)).
- Output is plain text by default and JSON with `--output json`.
- Exit codes are stable and documented, so scripts can rely on them.
- `vevse run <file>` runs a list of commands from a file, one per line, for
  simple scripted sessions without Octane.

Rules for the web page:

- Server-side HTML, written as templ components and compiled to Go
  (`templ generate`; the generated files are committed, so `go build` needs
  no extra tool).
- htmx sends the button actions and swaps page fragments. Live OCPP frames
  and EVSE states arrive over server-sent events (htmx SSE extension).
- Alpine.js handles small client-side state only, such as open panels and
  filters. Business logic stays on the server.
- htmx and Alpine.js are pinned and embedded in the binary with `go:embed`,
  so the page works offline and loads nothing from a CDN. There is no
  JavaScript build step.
- It is a control panel for local use, not a product. It has no login and
  binds to `127.0.0.1` unless the user sets another address.

Distribution:

- Binaries for Linux and macOS (amd64, arm64), built by goreleaser, as in
  Octane.
- The container image ([ADR 0004](0004-everest-image.md)).
- A GitHub Action in `action/`, which runs the image as a job service or step
  and exposes inputs such as `csms-url`, `ocpp-version`, `profile` and
  `script`.

## Consequences

- The station API must cover everything the surfaces need. A surface never
  talks to EVerest or Docker directly.
- The TUI follows lazygit and lazydocker: numbered panels, a main panel that
  follows the selection, and a menu with every action. Every movement works
  with the arrows, with the keys of vim and with the mouse.
- `vevse` uses a Charm library wherever one fits, before own code: Fang for
  the CLI help, Huh for forms, and the table, viewport, help, spinner,
  progress bar and text input of Bubbles.
- The TUI and the web page add dependencies (Charm libraries, templ) only to the
  binary, not to the station API package.
- A long-running process, `vevse serve`, owns the stations. Every other
  command is a client: it talks to the server over the gRPC API, so
  `vevse evse plug-in` works from a second terminal while the TUI runs.
  (Corrected on 2026-12-25: `vevse tui` is a client too. The stations go on
  when the user quits it.)
- The CLI client finds the server with `--server` or `VEVSE_SERVER` (default
  `127.0.0.1:50051`). It does not matter where each side runs:
  - native CLI to a native server,
  - native CLI to a server in a container:
    `docker run -p 50051:50051 ... vevse serve`, then
    `vevse --server 127.0.0.1:50051 evse plug-in --evse 1`,
  - CLI inside the container: `docker exec <container> vevse evse plug-in`,
  - CLI on another machine, with `--server host:port`.
- The client reads local files (profiles, scripts) and sends their content,
  not their path, so they work when the server runs in a container or on
  another machine.
- The client and the server check that they speak the same API version and
  report a clear error if not.
