package main

import (
	"strconv"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
)

// The poller owns mutable state. A scrape takes exactly one immutable snapshot.
type collector struct {
	current                                               atomic.Pointer[snapshot]
	source                                                string
	command                                               bool
	build, last, health, count, info, memory, sm, running *prometheus.Desc
}

func desc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("gpu_workload_"+name, help, labels, nil)
}

func newCollector(c config, initial *snapshot) *collector {
	source := "nvml"
	if c.demo {
		source = "demo"
	}
	keys := []string{"gpu", "uuid", "pid"}
	fields := append(keys, "context", "uid", "username", "process", "container_id", "container_name", "image", "image_id")
	if c.command {
		fields = append(fields, "command")
	}
	col := &collector{
		source: source, command: c.command,
		build:   desc("build_info", "Exporter version and data source.", "version", "source"),
		last:    desc("last_poll_timestamp_seconds", "Unix time when the latest completed poll started."),
		health:  desc("collector_success", "Whether collection completed without errors.", "collector"),
		count:   desc("processes", "Unique GPU processes per device.", "gpu", "uuid"),
		info:    desc("process_info", "Linux and container identity of the GPU process.", fields...),
		memory:  desc("memory_bytes", "GPU memory attributed to the process, in bytes.", keys...),
		sm:      desc("sm_utilization_ratio", "Latest measured SM utilization from zero to one.", keys...),
		running: desc("running_seconds", "Linux process age, in seconds.", keys...),
	}
	col.current.Store(initial)
	return col
}

func (c *collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{c.build, c.last, c.health, c.count, c.info, c.memory, c.sm, c.running} {
		ch <- d
	}
}

func (c *collector) Collect(ch chan<- prometheus.Metric) {
	s := c.current.Load()
	send := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	send(c.build, 1, version, c.source)
	send(c.last, s.Timestamp)
	for name, errs := range s.Errors {
		success := 1.0
		if len(errs) > 0 {
			success = 0
		}
		send(c.health, success, name)
	}
	counts := make(map[string]int, len(s.Devices))
	for _, w := range s.Workloads {
		counts[w.UUID]++
		p, id := w.Process, w.Identity
		var ctr container
		if w.Container != nil {
			ctr = *w.Container
		}
		labels := []string{strconv.Itoa(w.GPU), w.UUID, strconv.Itoa(int(p.PID))}
		details := append(labels, p.Context, id.UID, id.Username, id.Process, id.ContainerID, ctr.Name, ctr.Image, ctr.ImageID)
		if c.command {
			details = append(details, id.Command)
		}
		send(c.info, 1, details...)
		if p.Memory != nil {
			send(c.memory, float64(*p.Memory), labels...)
		}
		if p.SM != nil {
			send(c.sm, *p.SM, labels...)
		}
		if w.Running != nil {
			send(c.running, *w.Running, labels...)
		}
	}
	for uuid, index := range s.Devices {
		send(c.count, float64(counts[uuid]), strconv.Itoa(index), uuid)
	}
}
