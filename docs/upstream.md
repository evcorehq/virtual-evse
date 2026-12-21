# Following EVerest

Last checked: 2026-12-02, against the everest-core tag `2026.10.0` and `main`
at commit `49d6d6d`.

This page lists the EVerest facts that virtual-evse relies on. The pull request
that bumps the EVerest version checks each row again
([ADR 0012](adr/0012-following-upstream.md)).

## Pinned version

| Item | Value |
| --- | --- |
| everest-core release | `2026.10.0`, pinned in `EVEREST_VERSION` in `image/Dockerfile` |
| everest-ci build kit | `v1.6.0` (`ref_everest_ci` of everest-core `2026.10.0`), pinned in `EVEREST_CI_VERSION` |
| Release tag format | `YYYY.MM.patch`, for example `2026.02.2` |
| Recent releases | `2026.10.1` (not yet adopted), `2025.9.0`, `2025.10.0`, `2025.12.0`, `2025.12.1`, `2026.02.0`, `2026.02.1`, `2026.02.2`, `2026.10.0` |
| Repository | <https://github.com/EVerest/everest-core> (libocpp and the framework now live in `lib/everest/`) |

## Facts we rely on

| Fact | Where | Checked at |
| --- | --- | --- |
| `OCPPmulti` runs OCPP 1.6, 2.0.1 and 2.1 | `modules/EVSE/OCPPmulti` | `2026.10.0` |
| `Mode` takes `Only1.6`, `Only2`, `Prefer1.6`, `Prefer2`; default `Only2` | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| 2.0.1 or 2.1 is chosen by `InternalCtrlr.SupportedOcppVersions` | `lib/everest/ocpp/config/common/component_config/standardized/InternalCtrlr.json` | `main` |
| 1.6 is configured by the legacy JSON (`ChargePointConfigPath`) or by the device model only | `OCPPmulti/docs/index.rst` | `main` |
| SIL configs exist: `config-sil-ocpp.yaml`, `config-sil-ocpp201.yaml`, `config-sil-ocpp-multi.yaml`, `config-sil-ocpp-API.yaml`, `config-sil-two-evse.yaml` | `config/` | `2026.10.0` |
| Simulators: `YetiSimulator`, `EvManager`, `SlacSimulator`, `IMDSimulator`, `DCSupplySimulator` | `modules/Simulation`, `modules/EV` | `2026.10.0` |
| Car commands include `sleep`, `plugin`, `unplug`, `iec_wait_pwr_ready`, `draw_power_regulated`, `draw_power_fixed`, `pause`, `error_e`, `diode_fail`, `rcd_current`, `iso_*` | `modules/EV/EvManager/main` | `main` |
| Car topics: `everest_external/nodered/{connector_id}/carsim/cmd/enable`, `.../execute_charging_session`, `.../modify_charging_session` | `EvManager/main/car_simulatorImpl.cpp` | `2026.10.0` |
| Versioned API topics start with `everest_api/1/{api_type}/{module_id}/` and use `e2m` / `m2e` | `docs/source/reference/EVerest_API/*.yaml` | `main` |
| API modules used: `auth_token_provider_API`, `generic_error_raiser_API`, `evse_manager_consumer_API`, `ocpp_consumer_API`; later `evse_board_support_API`, `ev_board_support_API`, `powermeter_API` | `modules/API/EVerestAPI` | `2026.10.0` |

## Facts the image relies on

| Fact | Where | Checked at |
| --- | --- | --- |
| The build kit image is `ghcr.io/everest/everest-ci/build-kit-base`; everest-core removes its old `edm_tool` and adds `libsystemd-dev` on top | `.ci/build-kit/docker/Dockerfile` | `2026.10.0` |
| `EVEREST_INCLUDE_MODULES` (a CMake list) builds only the named modules | `cmake/everest-generate.cmake` | `2026.10.0` |
| everest-core's CI builds with tests on, which makes the build type `MinSizeRel` | `CMakeLists.txt`, `.ci/build-kit/scripts/compile.sh` | `2026.10.0` |
| `lib/everest/io` builds with `-Werror`; GCC 12 of the build kit reports a false `-Warray-bounds` in `src/mdns/mdns.cpp` (memcpy in `stl_algobase.h`), so the image passes `-Wno-error=array-bounds` | `lib/everest/io/src/CMakeLists.txt`, CI job of PR 9 | `2026.10.0` |
| everest-ci publishes `ghcr.io/everest/everest-ci/run-env-base`, the runtime base our image starts from | everest-ci `v1.6.0` | `v1.6.0` |

## Facts the config renderer relies on

To confirm when the renderer first starts EVerest (phase 3).

| Fact | Where | Checked at |
| --- | --- | --- |
| `OCPPmulti` needs `auth`, `evse_manager`, `security` and `system`; `display_message`, `reservation` and `evse_energy_sink` are optional | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| `ChargePointConfigPath` is the 1.6 JSON; `DeviceModelConfigPath` is the 2.x component config folder | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| The 1.6 JSON has the sections `Internal`, `Core` and `Security`, with `ChargePointId`, `CentralSystemURI`, `SecurityProfile` and `AuthorizationKey` | `lib/everest/ocpp/config/v16/config-docker.json` | `2026.10.0` |
| libocpp adds the station identity to `CentralSystemURI` and to `ocppCsmsUrl` | not yet checked | - |
| `EvManager` and `EvseManager` work without the ISO 15118 modules when `ac_hlc_enabled` is false | `EvManager/manifest.yaml`, `EvseManager/manifest.yaml` | `2026.10.0` |

## Changes on `main` after `2026.10.0`

These will reach us with the next release:

- The old `OCPP` (1.6) and `OCPP201` modules are removed. `OCPPmulti` is the
  only OCPP module. We use `OCPPmulti` from the start, so this does not
  affect us.
- `ocpp_device_model_API` is added.

## Images

- everest-demo publishes `ghcr.io/everest/everest-demo/manager`,
  `mqtt-server` and `nodered`. On 2026-12-02 its compose files use tag
  `2025.10.0-single-phase`, one year behind everest-core, with demo patches.
- We build our own image from the release tag
  ([ADR 0004](adr/0004-everest-image.md)).

## Related upstream work

- everest-core has its own OCPP test suite (`job_ocpp-tests.yml`, pytest with
  a CSMS mock). It tests EVerest, not a CSMS, but its scenarios are a useful
  reference for behaviour stories.
- CitrineOS documents a manual test setup with the everest-demo images:
  <https://citrineos.github.io/docs/core-concepts/testing-with-everest.html>.
