# ADR 0018: A YAML file for the options of a fleet

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

A fleet has more than ten options: the profile, the versions, the CSMS
addresses, the script, the random events, the times and the seed. The command
line became too long to type and to share. The profile and the script were
files of their own already.

## Decision

`--config FILE` (`-f`) reads the options from a YAML file.

1. **The keys are the names of the flags.** The code finds the flag of a key and
   sets it, so a new flag works in the file with no more code, and both have
   the same checks.
2. **The command line wins.** One file serves a small trial and a large run.
3. **The profile, the script and the random events can be in the file**, or in
   files of their own. A path starts at the folder of the config file.
4. **An unknown key is an error.**
5. **The client reads the file.** The gRPC API does not change.

The module `go.yaml.in/yaml/v3` reads the YAML. The YAML organization
maintains it, and cobra uses it already.

## Alternatives

- **Viper.** It adds many modules for formats and sources that nobody asked
  for, and does not refuse an unknown key by itself.
- **JSON, as the profile.** No new module, but no comments, and a script would
  be a list of quoted strings.

## Consequences

- One file describes a whole fleet, so it can live beside the tests of a CSMS.
- A renamed flag breaks config files, so it is a breaking change.
