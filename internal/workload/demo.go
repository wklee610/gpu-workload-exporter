package workload

import (
	"strings"

	"github.com/wklee610/gpu-workload-exporter/internal/gpu"
	"github.com/wklee610/gpu-workload-exporter/internal/metadata"
)

// Demo returns synthetic data without accessing the host.
func Demo(stamp float64, include bool) *Snapshot {
	const uuid = "GPU-demo"
	host := metadata.Identity{UID: "1000", Username: "alice", LoginUID: "1000", Initiator: "alice", InitiatorSource: "loginuid", Process: "python"}
	user := metadata.Identity{UID: "0", Username: "root", Initiator: "bob", InitiatorSource: "docker_label", Process: "python", ContainerID: strings.Repeat("a", 64)}
	if include {
		host.Command = "python train.py"
		user.Command = "python serve.py --port 8000"
	}
	image := &metadata.Container{Name: "inference", Image: "example/inference:v1", ImageID: "sha256:" + strings.Repeat("b", 64)}
	return &Snapshot{
		Timestamp: stamp, Devices: map[string]int{uuid: 0},
		Workloads: []Workload{
			{UUID: uuid, Process: gpu.Process{PID: 101, Context: "compute", Memory: new(uint64(8 << 30)), SM: new(0.86)}, Identity: host, Running: new(600.0)},
			{UUID: uuid, Process: gpu.Process{PID: 102, Context: "compute", Memory: new(uint64(4 << 30))}, Identity: user, Container: image, Running: new(7200.0)},
		},
		Errors: map[string][]string{"nvml": {}, "procfs": {}, "docker": {}},
	}
}
