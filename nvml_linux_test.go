//go:build linux && cgo

package main

import (
	"math"
	"strings"
	"testing"

	"github.com/NVIDIA/go-nvml/pkg/nvml"
)

type fakeDevice struct {
	nvml.Device
	uuid                        string
	compute, graphics           []nvml.ProcessInfo
	computeRC, graphicsRC, smRC nvml.Return
	samples                     []nvml.ProcessUtilizationSample
	since                       uint64
}

func (d *fakeDevice) GetUUID() (string, nvml.Return) { return d.uuid, nvml.SUCCESS }
func (d *fakeDevice) GetComputeRunningProcesses() ([]nvml.ProcessInfo, nvml.Return) {
	return d.compute, d.computeRC
}
func (d *fakeDevice) GetGraphicsRunningProcesses() ([]nvml.ProcessInfo, nvml.Return) {
	return d.graphics, d.graphicsRC
}
func (d *fakeDevice) GetProcessUtilization(since uint64) ([]nvml.ProcessUtilizationSample, nvml.Return) {
	d.since = since
	return d.samples, d.smRC
}

type fakeDriver struct {
	devices         []*fakeDevice
	initRC, countRC nvml.Return
	shutdowns       int
}

func (d *fakeDriver) Init() nvml.Return                  { return d.initRC }
func (d *fakeDriver) Shutdown() nvml.Return              { d.shutdowns++; return nvml.SUCCESS }
func (d *fakeDriver) DeviceGetCount() (int, nvml.Return) { return len(d.devices), d.countRC }
func (d *fakeDriver) DeviceGetHandleByIndex(i int) (nvml.Device, nvml.Return) {
	return d.devices[i], nvml.SUCCESS
}

func TestContextsAndLatestSM(t *testing.T) {
	d := &fakeDevice{
		uuid:     "GPU-0",
		compute:  []nvml.ProcessInfo{{Pid: 100, UsedGpuMemory: 128}},
		graphics: []nvml.ProcessInfo{{Pid: 101, UsedGpuMemory: math.MaxUint64}, {Pid: 100, UsedGpuMemory: 64}},
		samples: []nvml.ProcessUtilizationSample{
			{Pid: 100, TimeStamp: 8, SmUtil: 67}, {Pid: 100, TimeStamp: 6, SmUtil: 80},
			{Pid: 101, TimeStamp: 5, SmUtil: 15}, {Pid: 101, TimeStamp: 7, SmUtil: math.MaxUint32},
		},
	}
	n := nvidia{lib: &fakeDriver{devices: []*fakeDevice{d}}}
	got, errs := n.read(5)
	if len(errs) != 0 || len(got) != 1 || len(got[0].processes) != 2 || d.since != 5 {
		t.Fatalf("%+v %v", got, errs)
	}
	a, b := got[0].processes[0], got[0].processes[1]
	if a.PID != 100 || a.Context != "compute+graphics" || *a.Memory != 128 || *a.SM != 0.67 || b.Context != "graphics" || b.Memory != nil || b.SM != nil {
		t.Fatalf("%+v %+v", a, b)
	}
}

func TestUnsupportedAndLostGPU(t *testing.T) {
	n := nvidia{lib: &fakeDriver{devices: []*fakeDevice{
		{uuid: "GPU-0", compute: []nvml.ProcessInfo{{Pid: 12, UsedGpuMemory: math.MaxUint64}}, graphicsRC: nvml.ERROR_NOT_SUPPORTED, smRC: nvml.ERROR_NOT_SUPPORTED},
		{uuid: "GPU-1", computeRC: nvml.ERROR_GPU_IS_LOST},
		{uuid: "GPU-2"},
	}}}
	devices, errs := n.read(5)
	if len(errs) != 1 || !strings.Contains(errs[0], "GPU 1") || len(devices) != 2 || devices[1].uuid != "GPU-2" || len(devices[1].processes) != 0 {
		t.Fatalf("%+v %v", devices, errs)
	}
	if p := devices[0].processes[0]; p.Memory != nil || p.SM != nil {
		t.Fatalf("%+v", p)
	}
}

func TestDriverRecovery(t *testing.T) {
	lib := &fakeDriver{initRC: nvml.ERROR_LIBRARY_NOT_FOUND}
	n := nvidia{lib: lib}
	if _, errs := n.read(0); len(errs) == 0 || n.ready {
		t.Fatal("ignored missing library")
	}
	lib.initRC = nvml.SUCCESS
	if _, errs := n.read(0); len(errs) == 0 {
		t.Fatal("ignored zero devices")
	}
	lib.countRC = nvml.ERROR_DRIVER_NOT_LOADED
	if _, errs := n.read(0); len(errs) == 0 || n.ready || lib.shutdowns != 1 {
		t.Fatal("failed to reset driver")
	}
	lib.countRC = nvml.SUCCESS
	lib.devices = []*fakeDevice{{uuid: "GPU-0"}}
	if ds, errs := n.read(0); len(errs) != 0 || len(ds) != 1 {
		t.Fatal("did not recover")
	}
	n.close()
	n.close()
	if lib.shutdowns != 2 {
		t.Fatal("shutdown not idempotent")
	}
}
