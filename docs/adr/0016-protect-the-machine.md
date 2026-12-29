# ADR 0016: A fleet protects the machine it runs on

- **Status:** Accepted
- **Date:** 2026-12-26

Adds to [ADR 0015](0015-fleets.md).
[ADR 0021](0021-stop-failed-chargers-first.md) adds to this one.

## Context

A fleet often runs on a laptop, next to the CSMS and the other programs of
its user. 100 chargers with 3 sessions each, at 10x, on 4 CPUs and 16 GB, with
the engine and its database on the same machine, gave these figures on
2026-12-26:

| Per charger | Value |
| --- | --- |
| Memory | 87 MB |
| CPU | 2.9 % of a core on average |

The 4 CPUs were 78 % busy with everything on them. A machine with less memory
or fewer CPUs would swap, or the kernel would kill programs.

With Docker Desktop the containers run in a virtual machine. Its CPUs and
memory are the limit, and `vevse` outside of it cannot see them in the
operating system.

## Decision

1. **The server measures the machine that runs the containers.** One small
   container from the same image stays up, and `docker exec` reads
   `/proc/stat` and `/proc/meminfo` in it. That works the same on Linux and
   with Docker Desktop.
2. **The safe number is the smaller of two limits**, and at most 100: 20
   chargers per idle CPU, and 100 MB per charger out of the free memory less
   a reserve of 1 GB or 10 %.
3. **More than the safe number needs `--force`.** Without a number a fleet has
   the safe number of chargers.
4. **The guard looks every 5 s, and cannot be switched off.** Busy is 90 % CPU
   or less than 10 % free memory. While the machine is busy no charger starts.
   After 3 busy looks in a row, the chargers that wait give up. After 3 more,
   a charger that is done stops, or else the newest one, and so on. Below 5 %
   free memory each look counts.
5. **A stopped charger is not a failed one.** Its state is `stopped`, with the
   load as the reason. `vevse fleet run` exits with 1, because the run was not
   the one that was asked for.
6. **Without a reading the fleet goes on.** The log says once that there is
   no guard.

The process backend runs one station on this host, so it has no guard.

## Alternatives

- **`docker stats` or the Docker API.** They show the containers of the fleet,
  not the CSMS or the other programs that need the same memory.
- **A Go library that reads the load of the host.** It sees macOS, not the
  virtual machine with the containers, and it is one more dependency.
- **Limits for CPU and memory on each container.** They slow a charger down
  until its timers expire, which looks like a fault of the CSMS.

## Consequences

- Chargers can stop because of another program that is busy. The reason in the
  state shows that.
- The load of macOS or Windows around the virtual machine stays unknown.
- The figures come from one machine. A slower CPU takes fewer chargers, and
  there the guard decides.
