# virtual-evse in CI

A pull request of your CSMS can run a real charging session before the merge.
The job runs in the virtual-evse image, your CSMS runs beside it as a service,
and one script does the session and gives the verdict.

| File | Copy it to |
| --- | --- |
| [examples/ci/session.sh](../examples/ci/session.sh) | `charging/session.sh` in your repository |
| [examples/ci/github.yml](../examples/ci/github.yml) | `.github/workflows/charging.yml`, for GitHub Actions |
| [examples/ci/gitlab-ci.yml](../examples/ci/gitlab-ci.yml) | `.gitlab-ci.yml`, for GitLab CI |

Then change two things:

1. The image of your CSMS, and its port in `CSMS_URL`. A station adds its
   identity to that address: `ws://csms:9000/` becomes `ws://csms:9000/cp001`.
2. The station and the card. Your CSMS must know the station `cp001` and accept
   the card `AABBCCDD`. Create them before the script, or name others with
   `STATION` and `CARD`.

## GitHub Actions

```yaml
jobs:
  session:
    runs-on: ubuntu-latest
    container: ghcr.io/evcorehq/virtual-evse:0.6.0
    services:
      csms:
        image: ghcr.io/your-company/your-csms:latest
    steps:
      - uses: actions/checkout@v7
      - run: bash charging/session.sh
        env:
          CSMS_URL: ws://csms:9000/
```

There is no separate Action to install: the image has everything.

## GitLab CI

```yaml
charging-session:
  image:
    name: ghcr.io/evcorehq/virtual-evse:0.6.0
    entrypoint: [""]
  services:
    - name: registry.gitlab.com/your-company/your-csms:latest
      alias: csms
  variables:
    CSMS_URL: ws://csms:9000/
  script:
    - bash charging/session.sh
```

The runner needs the Docker or the Kubernetes executor. With Kubernetes the
services share the network of the job: use `ws://localhost:9000/`.

## What the script checks

```text
ok: vevse serve is up
ok: the CSMS answers BootNotification
ok: the CSMS accepts the station
ok: the CSMS answers the start of the transaction
ok: the CSMS answers the end of the transaction
```

The job fails when one of these does not happen in time, or when the CSMS
refuses the card. It then prints every OCPP message of the station, its
connection log and the log of the server. No message at all often means that
the CSMS does not know the station. The script takes less than a minute when
all goes well.

| Setting | Default | Meaning |
| --- | --- | --- |
| `CSMS_URL` | none | Address of the CSMS, without the identity of the station |
| `OCPP_VERSION` | `1.6` | `1.6`, `2.0.1` or `2.1` |
| `STATION` | `cp001` | Identity of the station |
| `CARD` | `AABBCCDD` | RFID card |

For more steps, change the session inside the script. The README lists the
[actions](../README.md#scripts).

This tests that a real charger works with your CSMS. To test the rules of OCPP,
use [Octane](https://github.com/evcorehq/octane).

## Many stations

A fleet needs `vevse serve --backend docker`, so it runs on a machine with
Docker, and not in a job container. On a GitHub runner, start your CSMS on
port 9000 of the machine first:

```yaml
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: stable
      - run: go install github.com/evcorehq/virtual-evse/cmd/vevse@v0.6.0
      - run: |
          vevse serve --backend docker --data-dir "$RUNNER_TEMP/vevse" &
          timeout 30 sh -c 'until vevse version; do sleep 1; done'
          vevse fleet run --config charging/fleet.yml
```

Copy [examples/fleet.yml](../examples/fleet.yml) and its script
[examples/session.txt](../examples/session.txt) to the folder `charging` of your
repository first, and change them to your needs.
`fleet run` exits with 1 when a session or a station failed.
