// Package workload builds point-in-time GPU workload snapshots.
package workload

import (
	"context"
	"fmt"
	"time"

	"github.com/wklee610/gpu-workload-exporter/internal/gpu"
	"github.com/wklee610/gpu-workload-exporter/internal/metadata"
)

type Workload struct {
	GPU       int                 `json:"gpu"`
	UUID      string              `json:"uuid"`
	Process   gpu.Process         `json:"process"`
	Identity  metadata.Identity   `json:"identity"`
	Container *metadata.Container `json:"container"`
	Running   *float64            `json:"running_seconds"`
}

type Snapshot struct {
	Timestamp float64             `json:"timestamp"`
	Devices   map[string]int      `json:"devices"`
	Workloads []Workload          `json:"workloads"`
	Errors    map[string][]string `json:"errors"`
}

func (s *Snapshot) Failed() bool {
	for _, errs := range s.Errors {
		if len(errs) > 0 {
			return true
		}
	}
	return false
}

// Sampler joins GPU, process and optional Docker metadata once per poll.
type Sampler struct {
	Reader                             gpu.Reader
	Interval                           time.Duration
	ProcRoot, PasswdFile, DockerSocket string
	DockerOwnerLabel                   string
	Demo, IncludeCommand               bool
}

// Sample returns a new snapshot that can be shared by concurrent scrapes.
func (c Sampler) Sample(ctx context.Context) *Snapshot {
	now := time.Now()
	stamp := float64(now.UnixMicro()) / 1e6
	if c.Demo {
		return Demo(stamp, c.IncludeCommand)
	}
	devices, failures := c.Reader.Read(uint64(max(0, now.Add(-c.Interval).UnixMicro())))
	s := &Snapshot{
		Timestamp: stamp,
		Devices:   map[string]int{},
		Workloads: []Workload{},
		Errors:    map[string][]string{"nvml": append([]string{}, failures...), "procfs": {}},
	}
	procErr := func(msg string) { s.Errors["procfs"] = append(s.Errors["procfs"], msg) }
	users, err := metadata.PasswdNames(c.PasswdFile)
	if err != nil {
		procErr("passwd unavailable")
	}
	identities := make(map[uint32]metadata.Identity)
	wanted := map[string]bool{}
	for _, d := range devices {
		s.Devices[d.UUID] = d.Index
		for _, p := range d.Processes {
			if _, seen := identities[p.PID]; seen {
				continue
			}
			id, ok := metadata.ReadIdentity(c.ProcRoot, p.PID, users, c.IncludeCommand)
			if !ok {
				procErr(fmt.Sprintf("incomplete metadata for PID %d", p.PID))
			}
			identities[p.PID] = id
			if id.ContainerID != "" {
				wanted[id.ContainerID] = true
			}
		}
	}
	uptime, ok := metadata.Uptime(c.ProcRoot)
	ticks := metadata.ClockTicks()
	if !ok || ticks <= 0 {
		procErr("uptime unavailable")
	}
	var containers map[string]*metadata.Container
	if c.DockerSocket != "" {
		s.Errors["docker"] = []string{}
		if len(wanted) > 0 {
			containers, err = metadata.DockerList(ctx, c.DockerSocket, wanted, c.DockerOwnerLabel)
			if err != nil {
				s.Errors["docker"] = []string{"container list failed: " + err.Error()}
			} else if len(containers) != len(wanted) {
				s.Errors["docker"] = []string{"container metadata incomplete"}
			}
		}
	}
	for _, d := range devices {
		for _, p := range d.Processes {
			id := identities[p.PID]
			container := containers[id.ContainerID]
			// Docker runs jobs through a daemon. Its login UID does not
			// identify the person who requested this container.
			if container != nil && container.Owner != "" {
				id.Initiator, id.InitiatorSource = container.Owner, "docker_label"
			}
			var age *float64
			if ok && ticks > 0 && id.Start != nil {
				age = new(max(0, uptime-float64(*id.Start)/ticks))
			}
			s.Workloads = append(s.Workloads, Workload{
				GPU: d.Index, UUID: d.UUID, Process: p, Identity: id,
				Container: container, Running: age,
			})
		}
	}
	return s
}
