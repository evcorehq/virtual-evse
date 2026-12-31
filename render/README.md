# render

```go
import "github.com/evcorehq/virtual-evse/render"
```

Package render turns a station profile into the files EVerest reads.

[Render] returns the manager configuration, a YAML file that lists the EVerest
modules of one station and connects them, and the OCPP settings:

- OCPP 1.6: the libocpp 1.6 keys that differ from EVerest's base configuration.
  OCPPmulti reads the base (ChargePointConfigPath), merges this file over it
  (UserConfigPath) and migrates the result into its device model on the
  station's first start (EnableLegacyConfigMigration).
- OCPP 2.0.1 and 2.1: the device model variables that differ from the EVerest
  defaults, such as the CSMS URL in NetworkConnectionProfiles and the version in
  InternalCtrlr.SupportedOcppVersions ([DeviceModelFile]). EVerest reads a
  folder with one file for each component instead ([ComponentConfigDir]):
  [ComponentConfig] makes it from this file and the folder of the EVerest
  installation.

The manager template derives from the SIL configuration
config-sil-ocpp-multi.yaml of EVerest everest-core 2026.10.0, so the rendered
file keeps that file's Apache-2.0 header. Every upstream fact the templates rely
on is listed in docs/upstream.md.

The manager configuration also starts the versioned EVerest API modules that the
station package drives: token_api (auth_token_provider_API, to present a token)
and evse_api_N (evse_manager_consumer_API, for the session events of EVSE N).

[Render] takes the station folder as EVerest sees it: the files go there, and
EVerest keeps the station's OCPP databases there. When EVerest runs in a
container, pass the path inside the container. A new host folder is a new
station.

render only writes bytes. Writing them to disk and starting EVerest belong to
the backend package.

## Example

Render the EVerest files of an OCPP 1.6 station with one AC EVSE.

```go
const (
    maxCurrentA = 32
    oneEVSE     = 1
    notDC       = 0
)

files, err := render.Render(profile.Profile{
    OCPPVersion:       profile.OCPP16,
    StationID:         "cp-example",
    CSMSURL:           "ws://csms.example:8081/",
    SecurityProfile:   profile.SecurityProfileNone,
    BasicAuthPassword: "",
    EVSEs:             oneEVSE,
    ConnectorType:     "cType2",
    MaxCurrentA:       maxCurrentA,
    Phases:            profile.ThreePhases,
    DCPowerW:          notDC,
    DCVoltageV:        notDC,
    Vendor:            "example vendor",
    Model:             "virtual-evse",
    FirmwareVersion:   "0.1",
    MeterInterval:     time.Minute,
    CSMSRootCA:        "",
    Certificate:       "",
    CertificateKey:    "",
    OrganizationName:  "",
    CountryName:       "",
}, "/var/lib/vevse/cp-example")
if err != nil {
    fmt.Println(err)

    return
}

_, hasSettings := files[render.OCPP16File]
manager := string(files[render.ManagerFile])

fmt.Println(hasSettings)
fmt.Println(strings.Contains(manager, "Mode: Only1.6"))
fmt.Println(strings.Contains(manager,
    `UserConfigPath: "/var/lib/vevse/cp-example/ocpp16.json"`))
```

Output:

```text
true
true
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Links`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#Links) | Links returns the names of the network links that a station needs: one for each EVSE of a DC charger, on which it talks to its car, and none for AC. |
| [`Files`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#Files) | Files maps a file name to its content. |
| [`ComponentConfig`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ComponentConfig) | ComponentConfig returns the files of ComponentConfigDir, by their path in it: the components of base with the values of a DeviceModelFile, and one EVSE with one connector for each EVSE of the station. |
| [`Render`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#Render) | Render validates the profile and returns the files EVerest needs for it: ManagerFile, and OCPP16File or DeviceModelFile. |
| [`ManagerFile`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ManagerFile) | ManagerFile is the EVerest manager configuration. |
| [`OCPP16File`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#OCPP16File) | OCPP16File is the libocpp 1.6 JSON configuration (OCPP 1.6 only). |
| [`DeviceModelFile`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#DeviceModelFile) | DeviceModelFile holds the device model variables to set (OCPP 2.0.1 and 2.1 only). |
| [`CertificatesDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#CertificatesDir) | CertificatesDir has everything about them. |
| [`CSMSRootFile`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#CSMSRootFile) | CSMSRootFile has the roots that the station trusts for the CSMS. |
| [`CertificateDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#CertificateDir) | CertificateDir has the client certificates of the station, each with its key in a file of the same name with the extension .key. |
| [`ComponentConfigDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ComponentConfigDir) | ComponentConfigDir is the folder, inside the station folder, where EVerest reads the device model of an OCPP 2.0.1 or 2.1 station (OCPPmulti DeviceModelConfigPath). |
| [`DeviceModelDB`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#DeviceModelDB) | DeviceModelDB is the database, inside the station folder, where EVerest keeps the device model of the station, with what the CSMS configured. |
| [`OCPPLogDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#OCPPLogDir) | OCPPLogDir is the folder, inside the station folder, where EVerest writes the log of every OCPP message it sends and receives (OCPPmulti MessageLogPath). |
| [`ErrDeviceModel`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ErrDeviceModel) | ErrDeviceModel is the error ComponentConfig wraps when the base has no component or variable of that name, or holds a file that is not a component. |
| [`ErrInvalidDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ErrInvalidDir) | ErrInvalidDir is the error Render wraps when the station folder is not an absolute path, or holds a character that the quoted YAML values of the manager configuration cannot hold as is: a double quote, a backslash or a control character. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/render).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[ComponentConfigDir]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ComponentConfigDir
[ComponentConfig]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#ComponentConfig
[DeviceModelFile]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#DeviceModelFile
[Render]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/render#Render
