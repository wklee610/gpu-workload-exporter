//go:build linux && cgo

package gpu

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/NVIDIA/go-nvml/pkg/nvml"
)

type driver interface {
	Init() nvml.Return
	Shutdown() nvml.Return
	DeviceGetCount() (int, nvml.Return)
	DeviceGetHandleByIndex(int) (nvml.Device, nvml.Return)
}

type nvidia struct {
	lib   driver
	ready bool
}

func NewReader() Reader { return &nvidia{lib: nvml.New()} }

func (n *nvidia) Close() {
	if n.ready {
		n.lib.Shutdown()
		n.ready = false
	}
}

func (n *nvidia) Read(since uint64) ([]Device, []string) {
	if !n.ready {
		if rc := n.lib.Init(); rc != nvml.SUCCESS {
			return nil, []string{"NVML: " + rc.Error()}
		}
		n.ready = true
	}
	count, rc := n.lib.DeviceGetCount()
	if rc != nvml.SUCCESS {
		msg := rc.Error()
		n.Close()
		return nil, []string{"NVML: " + msg}
	}
	if count == 0 {
		return nil, []string{"NVML: no visible devices"}
	}
	var devices []Device
	var failures []string
	for i := range count {
		d, err := n.readDevice(i, since)
		if err != nil {
			failures = append(failures, fmt.Sprintf("GPU %d: %v", i, err))
			continue
		}
		devices = append(devices, d)
	}
	return devices, failures
}

func (n *nvidia) readDevice(index int, since uint64) (Device, error) {
	h, rc := n.lib.DeviceGetHandleByIndex(index)
	if rc != nvml.SUCCESS {
		return Device{}, rc
	}
	uuid, rc := h.GetUUID()
	if rc != nvml.SUCCESS {
		return Device{}, rc
	}
	compute, rc := h.GetComputeRunningProcesses()
	if rc != nvml.SUCCESS {
		return Device{}, rc
	}
	graphics, rc := h.GetGraphicsRunningProcesses()
	if rc != nvml.SUCCESS && rc != nvml.ERROR_NOT_SUPPORTED {
		return Device{}, rc
	}
	byPID := map[uint32]*Process{}
	add := func(kind string, rows []nvml.ProcessInfo) {
		for _, row := range rows {
			p := byPID[row.Pid]
			if p == nil {
				p = &Process{PID: row.Pid, Context: kind}
				byPID[row.Pid] = p
			} else if p.Context == "compute" && kind == "graphics" {
				p.Context = "compute+graphics"
			}
			// NVML reports the same total for both contexts, not two allocations.
			if mem := row.UsedGpuMemory; mem != math.MaxUint64 && (p.Memory == nil || mem > *p.Memory) {
				p.Memory = &mem
			}
		}
	}
	add("compute", compute)
	add("graphics", graphics)
	d := Device{Index: index, UUID: uuid}
	if len(byPID) == 0 {
		return d, nil
	}
	if samples, rc := h.GetProcessUtilization(since); rc == nvml.SUCCESS {
		last := map[uint32]uint64{}
		for _, sample := range samples {
			p := byPID[sample.Pid]
			if p == nil || sample.SmUtil > 100 || sample.TimeStamp <= since || sample.TimeStamp <= last[sample.Pid] {
				continue
			}
			p.SM = new(float64(sample.SmUtil) / 100)
			last[sample.Pid] = sample.TimeStamp
		}
	}
	for _, p := range byPID {
		d.Processes = append(d.Processes, *p)
	}
	slices.SortFunc(d.Processes, func(a, b Process) int { return cmp.Compare(a.PID, b.PID) })
	return d, nil
}
