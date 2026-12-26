//go:build !linux || !cgo

package metadata

// Test fixtures use Linux USER_HZ when developing without Linux NVML.
func ClockTicks() float64 { return 100 }
