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
| 1.6 is configured by the device model. The legacy JSON is read only with `EnableLegacyConfigMigration: true`, once, while the device model database does not exist: the base (`ChargePointConfigPath`) with the user config (`UserConfigPath`) merged over it as a JSON merge patch | `OCPPmulti/manifest.yaml`, `charge_point_config_factory_v16.cpp` | `2026.10.0`, run locally 2026-12-21 |
| A relative `ChargePointConfigPath` is read from `share/everest/modules/OCPP/`; of the files there, `config.json` passes the 1.6 schema and `config-docker.json` fails it (its `Custom` section) | `generic_ocpp.cpp` `update_path`, run locally | `2026.10.0` |
| The OCPP databases default to fixed paths (`/tmp/ocpp_1_6_charge_point`, `share/.../device_model_storage.db`), so each station sets `DatabasePath`, `CoreDatabasePath`, `DeviceModelDatabasePath` and `EverestDeviceModelDatabasePath` in its own folder | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| OCPPmulti writes every OCPP message to `MessageLogPath`, default `/tmp/everest_ocpp_logs`, one file per connection named by time stamp (`.log`, and `.html` and `.security.log` with the formats of `config.json`); the renderer sets it to `ocpp-logs` in the station folder | `OCPPmulti/manifest.yaml`, run locally | `2026.10.0` |
| A token presented while the 1.6 station is not yet connected to the CSMS is authorized offline: the transaction starts without an Authorize request, and StartTransaction is queued. So a session that must show Authorize waits for the accepted BootNotification first | run locally (`rig/session.sh`, scratch CSMS) | `2026.10.0`, 2026-12-21 |
| `auth_token_provider_API` and `evse_manager_consumer_API` raise a communication fault unless the client checks in, so the renderer sets `cfg_communication_check_to_s: 0` | the modules' `manifest.yaml` | `2026.10.0` |
| SIL configs exist: `config-sil-ocpp.yaml`, `config-sil-ocpp201.yaml`, `config-sil-ocpp-multi.yaml`, `config-sil-ocpp-API.yaml`, `config-sil-two-evse.yaml` | `config/` | `2026.10.0` |
| Simulators: `YetiSimulator`, `EvManager`, `SlacSimulator`, `IMDSimulator`, `DCSupplySimulator` | `modules/Simulation`, `modules/EV` | `2026.10.0` |
| Car commands include `sleep`, `plugin`, `unplug`, `iec_wait_pwr_ready`, `draw_power_regulated`, `draw_power_fixed`, `pause`, `error_e`, `diode_fail`, `rcd_current`, `iso_*` | `modules/EV/EvManager/main` | `main` |
| Car topics: `everest_external/nodered/{connector_id}/carsim/cmd/enable`, `.../execute_charging_session`, `.../modify_charging_session` | `EvManager/main/car_simulatorImpl.cpp` | `2026.10.0` |
| Versioned API topics start with `everest_api/1/{api_type}/{module_id}/` and use `e2m` / `m2e` | `docs/source/reference/EVerest_API/*.yaml` | `main` |
| `{api_type}` is the module name without `_API`: `auth_token_provider_API` publishes under `everest_api/1/auth_token_provider/` | `pathname` in `docs/source/reference/EVerest_API/*.yaml` | `2026.10.0` |
| A token reaches `Auth` on `.../auth_token_provider/{module_id}/m2e/provided_token` as a `ProvidedIdToken` (`id_token.value`, `id_token.type`, `authorization_type`) | `auth_token_provider_API.yaml` | `2026.10.0` |
| `execute_charging_session` is refused unless the car is at control pilot A or B; `modify_charging_session` replaces the running list at once; a list that ends stops the simulation ticks, so a list ends with `sleep 36000` | `modules/EV/EvManager/docs/index.rst` | `2026.10.0` |
| `draw_power_regulated {A},{phases}` reads the current with `std::stod`; any phase value other than `3` means one phase | `EvManager/main/car_simulation.cpp` | `2026.10.0` |
| `iec_wait_pwr_ready` plugs the car in (control pilot B) and waits until the EVSE drives a PWM duty cycle between 7 % and 97 %, which it does once the session is authorized | `EvManager/main/car_simulation.cpp` | `2026.10.0` |
| `EvManager` enables the car simulation in `ready()` (`auto_enable`) and drops car commands that arrive before (log "Simulation disabled"); the API modules' heartbeats can come first, so the station waits for `Enabled` too | `EvManager/main/car_simulatorImpl.cpp`, run locally 2026-12-21 | `2026.10.0` |
| At start, `EvseManager` sends one session event per EVSE: `Enabled`, or `Disabled` when the EVSE starts disabled (for example made Inoperative by the CSMS before a restart, OCPP 1.6 section 5.2) | `EvseManager/Charger.cpp` `enable_disable_initial_state_publish`, `tests/ChargerTest.cpp`; `Enabled` run locally 2026-12-21 | `2026.10.0` |
| `rcd_current 30` makes the simulated station report a residual current error (OCPP 1.6: StatusNotification with `OtherError`); it goes away at unplug, and the session then ends as usual. `error_e` does not: `YetiSimulator` never clears its state E, so the session never ends and the connector stays unusable until a reboot | `modules/Simulation/YetiSimulator`, run locally 2026-12-25 | `2026.10.0` |
| After a stop in the middle of a transaction, the next boot from the same folder sends StopTransaction with the reason `PowerLoss` | run locally 2026-12-25 | `2026.10.0` |
| The same boot sends TransactionEvent `Ended` with `PowerLoss` in OCPP 2.0.1 and 2.1 only with `InternalCtrlr.ResumeTransactionsOnBoot: true`. The default is `false`: libocpp then forgets the transaction, and the CSMS never hears of its end. The renderer sets it. The name misleads: EvseManager ends the transaction, and does not resume it | `lib/ocpp/v2/evse.cpp`, `OCPPmulti/v2_chargepoint.cpp` `on_event_session_resumed` | `2026.10.0` |
| A TCP reset right after the station sent its WebSocket handshake can stop the OCPP connection for ever, without a retry or a log line: libwebsockets 5.0.0 then closes the socket with `LWS_CALLBACK_CLOSED_CLIENT_HTTP` and not with `CLIENT_CONNECTION_ERROR`, and libocpp does nothing with it. So `internal/relay` never ends the connection of a station with a reset | libwebsockets `core-net/service.c`, `core-net/close.c`; `websocket_libwebsockets.cpp`; run with a client of libwebsockets 2026-12-29 | `2026.10.0` |
| libwebsockets reads the environment variable `http_proxy` as `HOST:PORT`, and then opens every connection, `ws` and `wss`, with `CONNECT` through that proxy. The TLS handshake and the check of the host name are those of the CSMS. 5.0.0 does not cut the port off the host, so it looks up the whole text as a name: `127.0.0.1:3128` fails with `DNS NXDOMAIN`, and `localhost:3128.localhost` works where names below `.localhost` resolve. The manager gives its environment to the modules | libwebsockets `core-net/vhost.c`, `core-net/client/client.c` `lws_set_proxy`, `client/connect2.c`, `client/connect4.c`; run locally 2026-12-31 with `ws` and `wss` | `2026.10.0` |
| After a Reset the `System` module ends itself, and so the manager ends too: the service manager of a real station starts it again. `station` does that here | `modules/Misc/System/main/systemImpl.cpp` `handle_reset`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `System` keeps the reason of the next boot only with a `store` (`PersistentStore`). Without one, BootNotification of 2.0.1 and 2.1 says `PowerUp` after a Reset, not `RemoteReset` or `ScheduledReset` | `systemImpl.cpp` `handle_get_boot_reason`, run locally 2026-12-31 | `2026.10.0` |
| `OCPPmulti` closes the connection `ResetStopDelay` seconds after it accepts a Reset. With the default 0, a station of 2.0.1 or 2.1 reports the end of its transaction only after the boot, with `PowerLoss`, but B12.FR.04 of Part 2 wants `ImmediateReset`. The renderer sets 2: the end takes 1.3 s | `generic_ocpp.cpp` `cb_reset`, run locally 2026-12-31 | `2026.10.0` |
| `OCPPmulti` cannot reset one EVSE. It accepts such a Reset and does nothing, unless `EVSE.AllowReset` is `false`. The renderer sets that, so the answer is `Rejected` (B11.FR.09 of Part 2) | `generic_ocpp.cpp` `cb_reset`, `lib/ocpp/v2/functional_blocks/provisioning.cpp` `handle_reset_req` | `2026.10.0` |
| `YetiSimulator` takes faults of the board and the power meter on `everest_external/nodered/{connector_id}/carsim/error`, as `{"raise":"true","error_type":"MREC8EmergencyStop"}`. `raise` is a text. `DiodeFault` ends at once, so `fault` leaves it out | `modules/Simulation/YetiSimulator`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `YetiSimulator` creates the errors of the connector lock but does not raise them. `fault` sends them on `everest/modules/yeti_driver_{evse}/impl/connector_lock/error/{type}`, the internal topic between the modules, with `msg_type` `RaiseError` or `ClearError` | `modules/Simulation/YetiSimulator`, `lib/everest/framework`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `ConnectorLockFailedUnlock` and `ConnectorLockFailedLock` give `OtherError` in OCPP 1.6, where section 7.6 has `ConnectorLockFailure`. `MREC1ConnectorLockFailure` gives that code, with the vendor code `CX001`, and `CX001` in the NotifyEvent of 2.x, so `fault` uses it | run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `MREC17EVSEContactorFault` gives `OtherError` in OCPP 1.6, where section 7.6 has `PowerSwitchFailure`. The codes of all faults are on the website, in `reference/actions` | run with 1.6 on 2026-12-31 | `2026.10.0` |
| A fault gives StatusNotification with its error, and then `Faulted` (1.6), or NotifyEvent and StatusNotification `Faulted` (2.x). The transaction goes on: 2.x reports `SuspendedEVSE`, and the charge starts again after the end of the fault. `MREC3HighTemperature` and `MREC18CableOverTempDerate` are only reported | run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| Any `UnlockConnector` gets the answer `Unlocked` when the EVSE has a lock, also while the lock has a fault, so `UnlockFailed` cannot be simulated | `modules/EVSE/EvseManager` `force_unlock`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| An unknown card during a charge gives an Authorize request with 2.0.1 and 2.1, and nothing with 1.6 | run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `YetiSimulator` allows 32 A by itself (`max_current_A_import`), and always reports three phases as its hardware. So a station with one phase has `phase_count: 1` in the `EnergyNode` of each EVSE, and its cars draw from one phase | `YetiSimulator/manifest.yaml`, `board_support/evse_board_supportImpl.cpp`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| In OCPP 2.x `EVSE.SupplyPhases` and the `maxLimit` of `EVSE.Power` come from the board, so a station with one phase reports 3 and three times its power. `Connector.SupplyPhases` has no value. The component config cannot change them. Part 2 wants the real number of phases there. `ChargingStation.SupplyPhases` is right | `lib/everest/ocpp_module_common` `everest_device_model_storage.cpp`, run with 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| Without a charging profile, libocpp limits an EVSE to `CompositeScheduleDefaultLimitAmps`, 48 A, on `CompositeScheduleDefaultNumberPhases`, 3. A station with one phase then gets a third of its current with 2.0.1. The renderer sets both, and the limit in watt | `SmartChargingCtrlr.json`, run with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| `EnergyManager` gives the current in at most 100 slices of `slice_ampere`, 0.5 A by default, so an EVSE gets about 55 A at most. The renderer makes the slices larger above 40 A | `EnergyManager/EnergyManagerImpl.cpp` `run_optimizer`, run with 2.1 on 2026-12-31 | `2026.10.0` |
| The control pilot has no duty cycle above 80 A in AC charging: `EvseManager` then offers nothing. The renderer never allows more | `EvseManager/Charger.cpp` `ampere_to_duty_cycle` | `2026.10.0` |
| The simulated grid has 230 V and a line of 0.5 Ω per phase, so the voltage and the power drop with the current: 32 A give about 214 V and 6.9 kW per phase | `YetiSimulator/manifest.yaml`, run on 2026-12-31 | `2026.10.0` |
| In DC charging the car finds the charger with a multicast (SDP) on one interface, over IPv6 link-local. The loopback has no route for it. So `backend` makes a pair of virtual interfaces for each EVSE | `EVSE/Evse15118D20`, `EV/Ev15118`, run on GitHub with 1.6 and 2.1 on 2026-12-31 | `2026.10.0` |
| `SlacSimulator` keeps one state for all the EVSEs connected to it, and its `dlink_ready(false)` goes to each of them. So the end of a DC charge on one EVSE can stop the charge on another. The renderer makes one simulator for each EVSE | `Simulation/SlacSimulator`, read in the source on 2026-12-31 | `2026.10.0` |
| `EvManager` reads the energy, the current and the voltage that a DC car wants only from its config, so a running car cannot change them | `EV/EvManager/manifest.yaml`, run on GitHub with 1.6 and 2.1 on 2026-12-31 | `2026.10.0` |
| `EnergyManager` gives the power in slices of `slice_watt`, 500 W by default, and at most 100 of them. The renderer makes the slices larger above 40 kW | `EnergyManager/EnergyManagerImpl.cpp` `run_optimizer`, run on GitHub with 1.6 and 2.1 on 2026-12-31 | `2026.10.0` |
| The base config of OCPP 1.6 allows a charging profile in ampere only (`ChargingScheduleAllowedChargingRateUnit`), so it refuses one in watt. The renderer allows both for a DC charger. A limit then counts for the power on the DC side | `lib/everest/ocpp/config/v16/config.json`, run on GitHub with 1.6, 2.0.1 and 2.1 on 2026-12-31 | `2026.10.0` |
| In OCPP 2.x a DC EVSE reports `EVSE.SupplyPhases` 3, where Part 2 wants 0, and an `EVSE.Power` with a `maxLimit` 11% above its power, because both come from the simulated AC board | `everest_device_model_storage.cpp`, run on GitHub with 2.1 on 2026-12-31 | `2026.10.0` |
| `EvseSecurity` takes absolute paths in `csms_ca_bundle`, `csms_leaf_cert_directory` and `csms_leaf_key_directory`, and the last two can be one folder. It reads a key without a passphrase also when `private_key_password` is set, sends the intermediates that follow the certificate in its file, and writes the roots of `InstallCertificate` into the bundle, also when that file is not there yet | `modules/EVSE/EvseSecurity/manifest.yaml`; run locally 2026-12-31 with 1.6 and 2.1 | `2026.10.0` |
| `UseSslDefaultVerifyPaths` is `true` by default in every OCPP version: a station trusts the public authorities of its system for the CSMS, beside the installed roots | `common/websocket/websocket_libwebsockets.cpp`, `v2/device_model.cpp`, `InternalCtrlr.json` | `2026.10.0` |
| With OCPP 1.6 the certificate request of a station names `Security.CpoName` and `Internal.SeccLeafSubjectCountry`. Without them it says `C=DE, O=Pionix`, so a CSMS that checks the operator rejects it. With 2.0.1 and 2.1 the names are `SecurityCtrlr.OrganizationName` (default `Pionix`) and `ISO15118Ctrlr.CountryName`. The second has no default, and without it the station rejects the TriggerMessage with "Missing country" | run with 1.6, 2.0.1 and 2.1 against the evcore engine on 2026-12-31 (without the names: 1.6 and 2.1) | `2026.10.0` |
| A certificate request takes the organization as ASCII bytes (`MBSTRING_ASC`) and ignores the result of OpenSSL. `Energía` comes out as a name with two wrong characters, and a name of more than 64 bytes is left out without an error. So a profile takes printable ASCII only | read in `openssl_crypto_supplier.cpp`, and the same OpenSSL call run alone on 2026-12-31 | `2026.10.0` |
| A station checks a certificate from `CertificateSigned` against its roots for the CSMS, so the bundle needs the root of the CA that signs too | `lib/everest/evse_security`, read 2026-12-31 | `2026.10.0` |
| With OCPP 2.0.1 and 2.1 a second accepted BootNotification ends the `OCPPmulti` module (`terminate called without an active exception`), and the manager with it: `OcspUpdater::start` replaces a thread that still runs. A CSMS causes it when it triggers a BootNotification before it accepts the first one, which F06.FR.17 allows. `station` boots the station again, and an enrolment waits for it | `lib/everest/ocpp/lib/ocpp/v2/ocsp_updater.cpp`, run on 2026-12-31 | `2026.10.0` |
| With OCPP 1.6 a request that arrives in the first millisecond of the connection stops the station: `message_callback` logs "Received a message in disconnected state, this cannot be correct", gives no answer, and the station never sends its BootNotification. Codetics OCPP 1.0.0 triggers a BootNotification at once, so an enrolment with 1.6 can end with "the CSMS did not accept BootNotification" | `v16/charge_point_impl.cpp`, and 2 of 8 runs of the job "Certificates from codetics" on 2026-12-31 | `2026.10.0` |
| Each boot starts a new OCPP message log, named by its time; a message ends with an empty line and is flushed at once | `lib/everest/ocpp/lib/ocpp/common/ocpp_logging.cpp` | `2026.10.0` |
| `IdToken.value` is at most 36 characters; `IdTokenType` is `Central`, `eMAID`, `MacAddress`, `ISO14443`, `ISO15693`, `KeyCode`, `Local`, `NoAuthorization` | `types/authorization.yaml` | `2026.10.0` |
| The manager runs with only `--prefix` and `--config`; it writes `everest_persistent_store.db` into its working directory, so the process backend runs it in the station folder | run locally 2026-12-21 | `2026.10.0` |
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

Confirmed on 2026-12-21: EVerest 2026.10.0, built from the tag, started
from the rendered files alone and ran a full OCPP 1.6 transaction (boot,
authorize, start, meter values, stop). The same on 2026-12-25 with OCPP 2.1.

| Fact | Where | Checked at |
| --- | --- | --- |
| `OCPPmulti` needs `auth`, `evse_manager`, `security` and `system`; `display_message`, `reservation` and `evse_energy_sink` are optional | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| `ChargePointConfigPath` is the 1.6 JSON; `DeviceModelConfigPath` is the 2.x component config folder | `OCPPmulti/manifest.yaml` | `2026.10.0` |
| `SampledDataCtrlr.TxUpdatedInterval` is 120 in the component config. With 0, libocpp sends no periodic TransactionEvent, as OCPP 2.0.1 and 2.1 Part 2 (J02) say | `standardized/SampledDataCtrlr.json`, `lib/ocpp/v2/evse.cpp` | `2026.10.0` |
| The component config folder has one JSON file per component, in `standardized/` and `custom/`. libocpp reads that one folder, with no second one over it. The installed one is `share/everest/modules/OCPP201/component_config` (`OCPPmulti` uses it too). EVerest installs its `custom/` part, with 2 EVSEs, only with the CMake option `LIBOCPP_INSTALL_CUSTOM_COMPONENT_CONFIG` | `lib/everest/ocpp/config/v2/CMakeLists.txt`, `generic_ocpp.cpp` `update_path_v2` | `2026.10.0` |
| At the first start libocpp moves `InternalCtrlr.NetworkConnectionProfiles` (JSON text) into the `NetworkConfiguration` components, with the identity and the password of `SecurityCtrlr`, and empties it. Later it ignores the variable. So `station` removes `device_model_storage.db` when the settings of the profile change, for 1.6 too | `charge_point.cpp`, `ctrlr_component_variables.cpp` `migrate_from_blob_if_needed` | `2026.10.0` |
| The periodic event streams of OCPP 2.1 (use cases N11 to N14, the only ones with a SEND message) are not implemented | `lib/everest/ocpp/doc/v2/ocpp_2x_status.md` | `2026.10.0` |
| The 1.6 JSON has the sections `Internal`, `Core` and `Security`, with `ChargePointId`, `CentralSystemURI`, `SecurityProfile` and `AuthorizationKey` | `lib/everest/ocpp/config/v16/config-docker.json` | `2026.10.0` |
| A `CentralSystemURI` or `ocppCsmsUrl` without a scheme gets `ws` with security profiles 0 and 1, and `wss` with 2 and 3. One with a scheme that does not fit the profile is refused, so a 1.6 station whose URI has `ws://` cannot go from profile 1 to 2: it answers `Accepted`, and goes back after 20 s | `common/websocket/websocket_uri.cpp` `parse_and_validate`; run locally 2026-12-31 | `2026.10.0` |
| libocpp checks the password also when the security profile does not use it: at least 8 characters in 1.6, 16 to 40 in 2.x. The renderer leaves it out with security profiles 0 and 3 | `v16/profile_schemas/Security.json`, `common/component_config/standardized/SecurityCtrlr.json` in `lib/everest/ocpp/config` | `2026.10.0` |
| libocpp needs a firmware version of 1 to 50 characters and a vendor of 1 to 20, for every OCPP version. In OCPP the firmware version is optional (1.6 section 6.3, 2.x `ChargingStationType`), and 2.x allows a vendor of 50 | `v16/profile_schemas/Internal.json`, `common/component_config/standardized/InternalCtrlr.json` in `lib/everest/ocpp/config` | `2026.10.0` |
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
