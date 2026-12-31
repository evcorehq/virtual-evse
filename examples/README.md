# Examples

| File | Content |
| --- | --- |
| [station.json](station.json) | The profile of one OCPP 1.6 station |
| [session.txt](session.txt) | A script with one charging session |
| [fleet.yml](fleet.yml) | A fleet of three stations, one of each OCPP version |
| [car-park.yml](car-park.yml) | Twelve stations, three OCPP versions, four cars and random events |
| [../rig/cars.yml](../rig/cars.yml) | Four different cars for a fleet |
| [ci/session.sh](ci/session.sh) | One session as a test in CI |
| [ci/github.yml](ci/github.yml) | A GitHub Actions workflow that runs it |
| [ci/gitlab-ci.yml](ci/gitlab-ci.yml) | A GitLab CI job that runs it |

The README has a [quick start](../README.md#quick-start) with the first two.
[docs/ci.md](../docs/ci.md) explains the last three.

`ws://host.docker.internal:9000/` is port 9000 of your machine, as a container
sees it. Change it to the address of your CSMS.
