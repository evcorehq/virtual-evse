// SPDX-License-Identifier: MIT

package machine

// What a station needs, measured with 100 stations of EVerest 2026.10.0 on
// 4 CPUs (ADR 0016), and rounded up. The OCPP versions differ by 2 MB
// (docs/load-run.md).
const (
	// StationMemory is the memory of one station, in bytes.
	StationMemory = 100 << 20
	// StationsPerCPU is the number of stations that keep one CPU busy for
	// about 60 percent. The rest is for the CSMS and the user.
	StationsPerCPU = 20
)

const (
	percent = 100
	// The machine is busy above this CPU load, or below this part of free
	// memory. Below half of that it is critical.
	busyCPU      = 0.9
	busyFree     = 0.1
	criticalFree = 0.05
	// spareMemory stays free when stations start, or the busy part when
	// that is more.
	spareMemory = 1 << 30
)

// Load is how busy a machine is.
type Load struct {
	// CPUs is the number of CPUs.
	CPUs int
	// CPU is the part of the CPUs in use, from 0 to 1.
	CPU float64
	// Memory is the memory of the machine, and Free what programs can
	// still take, in bytes.
	Memory, Free int64
}

// Safe returns the number of stations that the machine can take on top of
// what runs now, 0 or more.
func (l Load) Safe() int {
	byCPU := float64(l.CPUs) * (allBusy - l.CPU) * StationsPerCPU
	spare := max(spareMemory, float64(l.Memory)*busyFree)
	byMemory := (float64(l.Free) - spare) / StationMemory

	return max(none, int(min(byCPU, byMemory)))
}

// IsBusy reports whether the machine should take no more stations now.
func (l Load) IsBusy() bool {
	return l.CPU >= busyCPU || l.freePart() < busyFree
}

// IsCritical reports whether the memory ends soon, so that the system could
// kill programs.
func (l Load) IsCritical() bool { return l.freePart() < criticalFree }

// Percent returns the CPU load as a whole percentage.
func (l Load) Percent() int { return int(l.CPU*percent + rounding) }

const (
	none     = 0
	one      = 1
	allFree  = 1
	allBusy  = 1
	rounding = 0.5
)

// freePart returns the free part of the memory, all of it when nobody
// measured.
func (l Load) freePart() float64 {
	if l.Memory == none {
		return allFree
	}

	return float64(l.Free) / float64(l.Memory)
}
