# Changelog

## 0.0.3

- Preserve `username` as the effective Linux account and add `loginuid`, `initiator` and `initiator_source` to JSON identity and the `gpu_workload_process_info` gauge.
- Resolve host initiators from the audit login UID. Missing and unset login UIDs are optional.
- Read only the selected owner label (default `gpu.owner`) for recognized Docker containers with Docker metadata enabled. This is a self-reported hint. Leave missing attribution empty.
- Show usernames and initiators side by side in the Grafana dashboard JSON. Add a per-initiator VRAM recording rule for central Prometheus and bundle the dashboard in Helm chart 0.0.3.

## 0.0.2

- Replace the Python runtime with a Go exporter using NVIDIA's NVML bindings and the Prometheus Go client.
- Provide Linux AMD64 and ARM64 archives, a non-root distroless image and Helm chart 0.0.2.
- Preserve the eight metric families, labels, CLI flags, JSON structure and opt-in command and Docker metadata.
- Add optional Prometheus Operator discovery with a ServiceMonitor and Helm values validation.
- Import Grafana dashboard 26296 with Prometheus. The temperature panel uses DCGM Exporter.
- Migrate pip installations to the binary or container. Live collection requires Linux, glibc and the NVIDIA driver.

## 0.0.1

- Collect NVIDIA compute and graphics processes with per-PID GPU memory and available SM samples.
- Resolve effective Linux user, process name, process age and Docker cgroup ID.
- Add optional image and container metadata via the Docker Unix socket and opt-in command arguments.
- Provide Prometheus exposition, JSON snapshots, demo mode and sample recording and alert rules.
