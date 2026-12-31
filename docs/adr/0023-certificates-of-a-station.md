# 0023. Certificates of a station and of a fleet

- Status: Accepted
- Date: 2026-12-31

Lifts the limit of [ADR 0015](0015-fleets.md) and
[ADR 0017](0017-fleets-of-several-versions.md) to security profiles 0 and 1.

## Context

Security profiles 2 and 3 need certificates, and vevse had no place for them. A
station trusted only the public authorities of its image, so it could not
connect to a CSMS with a CA of its own. Profile 3 never worked.

In profile 3 the CSMS checks two names in the certificate of a station: the
owner in the organizationName, and the serial number in the commonName (OCPP
2.0.1 and 2.1 Part 2, A00.FR.404 and A00.FR.405). Each station has a certificate
of its own (A00.FR.427).

## Decision

1. **The profile has the PEM texts**: the root of the CSMS, the certificate and
   its key. So they reach a server and a container the same way as the password.
   The command line reads them from files.
2. **With a root of its own a station trusts no other**, until the CSMS installs
   more. Without one it trusts the public authorities, as before.
3. **A profile can have more than its security profile needs**, because a CSMS can
   raise the security profile while the station runs.
4. **vevse checks that the certificates can work, and not who they are for.** A
   wrong name is a test of the CSMS.
5. **A fleet has a CA**, and issues a certificate for each station: the serial
   number as commonName, the organizationName of the CA. It refuses a CA without
   one, and identities longer than a serial number, since two of them could be
   the same.
6. **Every station has its own certificate folder**, in the station folder.
   EVerest has one for all. As with the settings, other certificates in the
   profile replace what is there, and the same ones keep what the CSMS installed.

## Alternatives

- **A folder with one certificate per station for a fleet.** The user would have
  to make up to 100 of them, with the right names.
- **A CA that vevse makes itself.** The CSMS must trust it before the fleet
  starts, so the user needs its file in any case.

## Consequences

- The gRPC API carries private keys without TLS, as it does with passwords.
- Roots that somebody has put into the certificate folder of an EVerest
  installation have no effect any more. `csms_root_ca` takes their place.
- A fleet issues new certificates at each start, so it does not keep those that
  the CSMS signed in an earlier run.
