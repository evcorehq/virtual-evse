# Recordings

The videos, the pictures and the chart data of the [website](../../website). Every
one comes from a real run, so record them again when the output of `vevse`
changes.

| File | Makes |
| --- | --- |
| [tour.tape](tour.tape) | `tour.mp4`: `vevse tui` with a fleet of 12 stations |
| [actions.tape](actions.tape) | `actions.mp4`: the list of actions of one station |
| [first-session.tape](first-session.tape) | `first-session.mp4`: one station, one charge |
| [network-loss.tape](network-loss.tape) | `network-loss.mp4`: a car leaves while the station is offline |
| [fleet-run.tape](fleet-run.tape) | `fleet-run.mp4`: `vevse fleet run` with three stations |
| [screens.tape](screens.tape) | The pictures in `website/static/img/tui`, one frame each |
| [charger.tape](charger.tape) | `form.webp` and `charger.webp` in the same folder |
| [record-data.sh](record-data.sh) | The logs behind the charts and the message explorer |

## What you need

- [VHS](https://github.com/charmbracelet/vhs) with `ttyd` and `ffmpeg`, `tmux`,
  and the font JetBrains Mono.
- A CSMS on port 9000 that knows the stations `cp001` to `cp012` and `cp020`,
  their cards from `vevse fleet list`, and the card `AABBCCDD`. The wrong card
  `DEADBEEF` must be unknown. We used the evcore engine with `tcsms`.
- `vevse serve --backend docker` with an empty `--data-dir`.

## Record

Run each tape at the root of the repository. It writes to
`website/static/video`:

```sh
vhs docs/recordings/tour.tape
```

A picture is one frame of a video:

```sh
ffmpeg -ss 6 -i screens.mp4 -frames:v 1 -quality 88 station.webp
```

`screens.mp4` and `charger.mp4` are only the source of the pictures. Do not commit
them.

## Chart data

`record-data.sh` runs the four cars of [rig/cars.yml](../../rig/cars.yml) and
one session of each OCPP version. It takes about 15 minutes. Add the summary of
a car park as `car-park.txt`, and write the data of the website:

```sh
docs/recordings/record-data.sh out/data
vevse fleet run --config examples/car-park.yml > out/data/car-park.txt
node website/scripts/chart-data.mjs out/data
```
