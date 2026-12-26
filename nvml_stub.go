//go:build !linux || !cgo

package main

// Permit local demo and tests on development machines without Linux NVML.
type unsupportedGPU struct{}

func newReader() gpuReader    { return unsupportedGPU{} }
func (unsupportedGPU) close() {}
func (unsupportedGPU) read(uint64) ([]device, []string) {
	return nil, []string{"NVML: live collection requires a Linux build with CGO enabled"}
}
func clockTicks() float64 { return 100 }
