//go:build !linux || !cgo

package gpu

// Permit local demo and tests on development machines without Linux NVML.
type unsupportedGPU struct{}

func NewReader() Reader       { return unsupportedGPU{} }
func (unsupportedGPU) Close() {}
func (unsupportedGPU) Read(uint64) ([]Device, []string) {
	return nil, []string{"NVML: live collection requires a Linux build with CGO enabled"}
}
