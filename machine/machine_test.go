//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package machine_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/machine"
)

const (
	cpus     = 4
	gigabyte = 1 << 30
	memory   = 16 * gigabyte
	half     = 0.5
	none     = 0
	one      = 1
	two      = 2
)

var errRead = errors.New("no docker")

func TestLoad_limits(t *testing.T) {
	t.Parallel()

	const (
		// 10 % of the memory stays free: 2.4 GB are left.
		byMemory = 24

		calm     = "busy: false, critical: false"
		busy     = "busy: true, critical: false"
		critical = "busy: true, critical: true"
	)

	for _, test := range []struct {
		name string
		cpu  float64
		free int64
		safe int
		want string // busy, critical
	}{
		{"idle", none, memory, cpus * machine.StationsPerCPU, calm},
		{
			"half of the CPUs", half, memory,
			half * cpus * machine.StationsPerCPU, calm,
		},
		{"memory is the limit", none, cpus * gigabyte, byMemory, calm},
		{"CPU busy", one, memory, none, busy},
		{"memory short", none, gigabyte, none, busy},
		{"memory ends", none, gigabyte / two, none, critical},
	} {
		load := machine.Load{
			CPUs: cpus, CPU: test.cpu, Memory: memory, Free: test.free,
		}

		got := fmt.Sprintf("busy: %t, critical: %t", load.IsBusy(),
			load.IsCritical())
		if load.Safe() != test.safe || got != test.want {
			t.Errorf("%s: safe number %d, want %d; %s",
				test.name, load.Safe(), test.safe, got)
		}
	}
}

// A small machine keeps 1 GB, not 10 %.
func TestLoad_smallMachine(t *testing.T) {
	t.Parallel()

	load := machine.Load{
		CPUs: one, CPU: none, Memory: two * gigabyte,
		Free: gigabyte + machine.StationMemory,
	}
	if got := load.Safe(); got != one {
		t.Errorf("safe number %d, want 1", got)
	}
}

func TestLoad_notMeasured(t *testing.T) {
	t.Parallel()

	var load machine.Load
	if load.IsBusy() || load.IsCritical() {
		t.Error("nobody measured, but the machine is busy")
	}
}

// proc returns the text of a machine whose CPUs worked and rested for these
// ticks since its start.
func proc(work, rest int) string {
	return fmt.Sprintf("cpu  %d 0 0 %d 5 0 0 0 77 88\n"+
		"cpu0 1 0 0 1\ncpu1 1 0 0 1\nintr 12 0\nctxt 3\n"+
		"MemTotal:       2048 kB\nMemFree: 10 kB\nMemAvailable: 1024 kB\n",
		work, rest)
}

// clocked is a machine with 75 % of its CPUs in use.
type clocked struct {
	start time.Time
	reads int
}

func readClocked(source *clocked) machine.ReadFunc {
	const work, rest, booted = 3, 1, 100

	return func(context.Context) (string, error) {
		source.reads++
		ticks := int(time.Since(source.start)/time.Millisecond) + booted

		return proc(ticks*work, ticks*rest), nil
	}
}

func TestMeter_Load(t *testing.T) {
	t.Parallel()

	const (
		first  = 2 // two readings for the first load
		again  = 2 // the same load again
		since  = 3 // the load since the last call
		tooOld = 5 // the last reading is too old
	)

	synctest.Test(t, func(t *testing.T) {
		source := &clocked{start: time.Now(), reads: none}
		meter := machine.NewMeter(readClocked(source))

		wantLoad(t, meter, source, first)
		time.Sleep(time.Millisecond)
		wantLoad(t, meter, source, again)
		time.Sleep(time.Second)
		wantLoad(t, meter, source, since)
		time.Sleep(time.Hour)
		wantLoad(t, meter, source, tooOld)
	})
}

func wantLoad(
	t *testing.T,
	meter *machine.Meter,
	source *clocked,
	reads int,
) {
	t.Helper()

	const text = "2 CPUs at 75%, 1048576 of 2097152 free"

	load, err := meter.Load(t.Context())
	got := fmt.Sprintf("%d CPUs at %d%%, %d of %d free", load.CPUs,
		load.Percent(), load.Free, load.Memory)

	if err != nil || got != text || source.reads != reads {
		t.Errorf("%s, %v with %d readings, want %d", got, err, source.reads,
			reads)
	}
}

func TestMeter_errors(t *testing.T) {
	t.Parallel()

	for name, read := range map[string]machine.ReadFunc{
		"no answer": func(context.Context) (string, error) {
			return "", errRead
		},
		"other text": func(context.Context) (string, error) {
			return "cpu\nMemTotal: x\n", nil
		},
	} {
		_, err := machine.NewMeter(read).Load(t.Context())
		if !errors.Is(err, machine.ErrUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMeter_canceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	meter := machine.NewMeter(func(context.Context) (string, error) {
		cancel() // between the two readings

		return proc(one, one), nil
	})

	_, err := meter.Load(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// A reading that ends early must not bring back the load of before.
func TestMeter_forgetsAfterAnError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		canceled := func() {}
		read := workFor(time.Minute)

		meter := machine.NewMeter(func(context.Context) (string, error) {
			canceled()

			return read(), nil
		})

		atWork := isBusy(t, meter)

		time.Sleep(time.Hour)

		ctx, cancel := context.WithCancel(t.Context())
		canceled = cancel

		_, err := meter.Load(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want Canceled", err)
		}

		atRest := isBusy(t, meter)
		if !atWork || atRest {
			t.Errorf("busy at work: %t, at rest: %t", atWork, atRest)
		}
	})
}

// workFor returns what a machine reports whose CPUs work for the given time,
// and rest from then on.
func workFor(limit time.Duration) func() string {
	began := time.Now()

	return func() string {
		passed := time.Since(began)
		worked := min(passed, limit)

		return proc(int(worked/time.Millisecond),
			int((passed-worked)/time.Millisecond))
	}
}

func isBusy(t *testing.T, meter *machine.Meter) bool {
	t.Helper()

	load, err := meter.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return load.IsBusy()
}
