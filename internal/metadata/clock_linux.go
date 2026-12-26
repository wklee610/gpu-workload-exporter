//go:build linux && cgo

package metadata

// #include <unistd.h>
import "C"

func ClockTicks() float64 { return float64(C.sysconf(C._SC_CLK_TCK)) }
