package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Nil measurements mean unavailable. An observed zero is a valid sample.
type process struct {
	PID     uint32   `json:"pid"`
	Context string   `json:"context"`
	Memory  *uint64  `json:"memory_bytes"`
	SM      *float64 `json:"sm_ratio"`
}
type device struct {
	index     int
	uuid      string
	processes []process
}
type workload struct {
	GPU       int        `json:"gpu"`
	UUID      string     `json:"uuid"`
	Process   process    `json:"process"`
	Identity  identity   `json:"identity"`
	Container *container `json:"container"`
	Running   *float64   `json:"running_seconds"`
}
type snapshot struct {
	Timestamp float64             `json:"timestamp"`
	Devices   map[string]int      `json:"devices"`
	Workloads []workload          `json:"workloads"`
	Errors    map[string][]string `json:"errors"`
}

func (s *snapshot) failed() bool {
	for _, errs := range s.Errors {
		if len(errs) > 0 {
			return true
		}
	}
	return false
}

type gpuReader interface {
	read(since uint64) ([]device, []string)
	close()
}

func (c config) sample(ctx context.Context, reader gpuReader) *snapshot {
	now := time.Now()
	stamp := float64(now.UnixMicro()) / 1e6
	if c.demo {
		return demo(stamp, c.command)
	}
	devices, failures := reader.read(uint64(max(0, now.Add(-c.interval).UnixMicro())))
	s := &snapshot{stamp, map[string]int{}, []workload{}, map[string][]string{"nvml": append([]string{}, failures...), "procfs": {}}}
	procErr := func(msg string) { s.Errors["procfs"] = append(s.Errors["procfs"], msg) }
	users, err := passwdNames(c.passwd)
	if err != nil {
		procErr("passwd unavailable")
	}
	identities := make(map[uint32]identity)
	wanted := map[string]bool{}
	for _, d := range devices {
		s.Devices[d.uuid] = d.index
		for _, p := range d.processes {
			if _, seen := identities[p.PID]; seen {
				continue
			}
			id, ok := readIdentity(os.ReadFile, filepath.Join(c.proc, strconv.Itoa(int(p.PID))), users, c.command)
			if !ok {
				procErr(fmt.Sprintf("incomplete metadata for PID %d", p.PID))
			}
			identities[p.PID] = id
			if id.ContainerID != "" {
				wanted[id.ContainerID] = true
			}
		}
	}
	uptime, ok := readUptime(c.proc)
	ticks := clockTicks()
	if !ok || ticks <= 0 {
		procErr("uptime unavailable")
	}
	var containers map[string]*container
	if c.socket != "" {
		s.Errors["docker"] = []string{}
		if len(wanted) > 0 {
			containers, err = dockerList(ctx, c.socket, wanted)
			if err != nil {
				s.Errors["docker"] = []string{"container list failed: " + err.Error()}
			} else if len(containers) != len(wanted) {
				s.Errors["docker"] = []string{"container metadata incomplete"}
			}
		}
	}
	for _, d := range devices {
		for _, p := range d.processes {
			id := identities[p.PID]
			var age *float64
			if ok && ticks > 0 && id.Start != nil {
				age = new(max(0, uptime-float64(*id.Start)/ticks))
			}
			s.Workloads = append(s.Workloads, workload{d.index, d.uuid, p, id, containers[id.ContainerID], age})
		}
	}
	return s
}

func readUptime(root string) (float64, bool) {
	data, err := os.ReadFile(filepath.Join(root, "uptime"))
	fields := strings.Fields(string(data))
	if err != nil || len(fields) == 0 {
		return 0, false
	}
	up, err := strconv.ParseFloat(fields[0], 64)
	return up, err == nil && up >= 0 && !math.IsInf(up, 0)
}

func demo(stamp float64, include bool) *snapshot {
	const uuid = "GPU-demo"
	host := identity{UID: "1000", Username: "alice", Process: "python"}
	user := identity{UID: "0", Username: "root", Process: "python", ContainerID: strings.Repeat("a", 64)}
	if include {
		host.Command = "python train.py"
		user.Command = "python serve.py --port 8000"
	}
	image := &container{"inference", "example/inference:v1", "sha256:" + strings.Repeat("b", 64)}
	return &snapshot{stamp, map[string]int{uuid: 0}, []workload{
		{0, uuid, process{101, "compute", new(uint64(8 << 30)), new(0.86)}, host, nil, new(600.0)},
		{0, uuid, process{102, "compute", new(uint64(4 << 30)), nil}, user, image, new(7200.0)},
	}, map[string][]string{"nvml": {}, "procfs": {}, "docker": {}}}
}
