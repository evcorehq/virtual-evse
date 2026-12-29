# ADR 0020: An image per release, and CI jobs in place of an Action

- **Status:** Accepted
- **Date:** 2026-12-29

This replaces the image tag of [ADR 0004](0004-everest-image.md) and the GitHub
Action of [ADR 0013](0013-user-surfaces.md). The rest of both stays.

## Context

Every release of `vevse` started the image `:main`, so a change on `main` could
break the users of a release. ADR 0004 planned a tag with both versions, such
as `0.1.0-everest-2026.10.0`, and ADR 0013 a GitHub Action. Neither was built.
An Action serves GitHub alone, and people also use GitLab CI.

## Decision

1. **Each release has an image with its version**, such as `0.2.0`. `latest` is
   the highest release. The label `dev.evcore.everest.version` names the EVerest
   version.
2. **`vevse` of a release starts the image of the same release.** Any other
   build starts `:main`. `--image` names another one.
3. **A CI job runs in the image**, on GitHub Actions and on GitLab CI, with the
   CSMS as a service. We document both ([ci.md](../ci.md)) and keep one script
   for them in `examples/ci`. We build no Action of our own.

## Consequences

- A test that pins `vevse` also pins EVerest.
- The Image workflow stops when `vevse` in the image of a tag does not report
  that version: it would start `:main`.
- The users copy a script of some 90 lines to their repository. An Action can
  still wrap it later.
