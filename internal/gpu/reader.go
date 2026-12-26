// Package gpu samples NVIDIA devices and their running processes.
package gpu

// Process holds one PID on a device. Nil measurements mean unavailable.
// An observed zero is a valid sample.
type Process struct {
	PID     uint32   `json:"pid"`
	Context string   `json:"context"`
	Memory  *uint64  `json:"memory_bytes"`
	SM      *float64 `json:"sm_ratio"`
}

// Device includes idle GPUs whose process lists are empty.
type Device struct {
	Index     int
	UUID      string
	Processes []Process
}

// Reader polls physical GPUs. Read accepts a Unix timestamp in microseconds.
type Reader interface {
	Read(since uint64) ([]Device, []string)
	Close()
}
