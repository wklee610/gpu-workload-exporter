# GPU Workload Exporter

[![License](https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square)](LICENSE)
[![Release](https://img.shields.io/github/v/release/wklee610/gpu-workload-exporter?style=flat-square)](https://github.com/wklee610/gpu-workload-exporter/releases/latest)
[![Release downloads](https://img.shields.io/github/downloads/wklee610/gpu-workload-exporter/total?style=flat-square&logo=github)](https://github.com/wklee610/gpu-workload-exporter/releases)
[![Docker pulls](https://img.shields.io/docker/pulls/wklee610/gpu-workload-exporter?style=flat-square&logo=docker&logoColor=white)](https://hub.docker.com/r/wklee610/gpu-workload-exporter)
[![GPU metrics dashboard imports](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fgrafana.com%2Fapi%2Fdashboards%2F26296&query=%24.downloads&label=gpu%20metrics%20dashboard&suffix=%20imports&color=F46800&logo=grafana&logoColor=white&style=flat-square&cacheSeconds=300)](grafana/)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/gpu-workload-exporter&style=flat-square)](https://artifacthub.io/packages/helm/gpu-workload-exporter/gpu-workload-exporter)

[한국어 설치 가이드](README.ko.md) · [Metrics](#metrics) · [Prometheus examples](examples/) · [Changelog](CHANGELOG.md)

Find the Linux user, process and Docker image behind each NVIDIA GPU workload with this Go exporter for Prometheus. Run one exporter per Linux host alongside DCGM Exporter. It reads NVML and procfs and serves a snapshot at `/metrics` for your existing Prometheus.

| Question | Data in 0.0.2 |
| --- | --- |
| Who is running this process? | Effective Linux UID, username and host PID |
| What is running? | Process name, optional command line, compute or graphics context |
| Which container? | Docker cgroup ID, optional container name, image reference and image ID |
| How much GPU capacity does it use? | Per-process VRAM and the latest available SM utilization sample |

## Grafana dashboard

[![NVIDIA GPU Workloads in Grafana with simulated data](grafana/preview.png)](grafana/)

In Grafana, open **Dashboards → New → Import**, enter **26296**, then select Prometheus. You can also [import the JSON](grafana/). Compare GPU memory by user, inspect active processes and Docker images, and correlate workload activity with DCGM temperature. The screenshot shows simulated data from four hosts.

## Upgrading from 0.0.1

Version 0.0.2 replaces the Python application with Go. Update the container tag or install the Linux binary. Keep your Prometheus scrape configuration, recording rules and Grafana dashboard. The CLI options and JSON fields are unchanged. There is no Python wheel for 0.0.2. To roll back, use the [0.0.1 release](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.1) or the `0.0.1` image tag.

## Pull the image

The public [Docker Hub image](https://hub.docker.com/r/wklee610/gpu-workload-exporter/tags) supports Linux on AMD64 and ARM64. Use the versioned tag.

```sh
docker pull wklee610/gpu-workload-exporter:0.0.2
docker run --rm wklee610/gpu-workload-exporter:0.0.2 --demo --once
```

## Install with Helm

The [Helm chart](charts/gpu-workload-exporter/) deploys a DaemonSet on selected NVIDIA nodes. Check your GPU runtime, node labels and namespace policy before installing. See the [ServiceMonitor and Grafana example](charts/gpu-workload-exporter/README.md#prometheus-operator-and-grafana) for optional integration with Prometheus Operator and the Grafana sidecar.

```sh
helm repo add gwe https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/helm-repo
helm repo update gwe
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.2
```

## Build from source

Run from the repository root. Demo mode generates two synthetic processes without reading the host or loading a driver.

```sh
docker build -t gpu-workload-exporter:0.0.2 .
docker run --rm gpu-workload-exporter:0.0.2 --demo --once --include-command
```

To try a scrape, run the following container and visit [the metrics endpoint](http://127.0.0.1:9837/metrics). Omit `--demo` for real data.

```sh
docker run --rm -p 127.0.0.1:9837:9837 gpu-workload-exporter:0.0.2 --demo --listen 0.0.0.0
```

## Deploy on an NVIDIA host

Use a Linux host with an NVIDIA driver, [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html) and Docker Compose 2.30 or newer. Check that `nvidia-smi` works first.

```sh
docker compose up -d --build
curl -fsS http://127.0.0.1:9837/metrics
```

The base [Compose service](compose.yaml) runs as UID 65534 with capabilities dropped, a read-only root filesystem and host PID and cgroup namespaces. It reads the host passwd file and publishes on host loopback. Only attach trusted clients to the container network. The exporter has no built-in authentication or TLS.

### Include Docker names and images

The base service resolves Docker IDs from cgroup v1 and v2 paths. For image metadata, point `--docker-socket` at a trusted Unix socket that supports `GET /containers/json`. The exporter lists running containers once per poll when Docker IDs are present. It does not call the Docker CLI or inspect container environments.

**Docker socket access is highly privileged.** A read-only bind mount still permits mutating API calls. Prefer a proxy restricted to this single GET endpoint. The optional [Compose overlay](compose.docker.yaml) grants direct daemon access on a trusted host with a standard rootful Docker installation.

```sh
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose -f compose.yaml -f compose.docker.yaml up -d --build
```

### Inspect full commands on demand

With the Docker overlay running, get one local JSON snapshot including commands and images. For the base service omit the socket flag.

```sh
docker compose exec -T gpu-workload-exporter gpu-workload-exporter \
  --once --include-command --passwd /host/etc/passwd \
  --docker-socket /var/run/docker.sock
```

This starts a separate one-shot process. The running exporter keeps its configuration. The command string reconstructs the current NUL-delimited argv using shell quoting. Processes can rewrite argv, and notebooks or interpreters can run code that argv does not describe.

**Commands can contain credentials.** Command collection is off by default. Enabling `--include-command` on the server exposes unredacted command lines as a label on `gpu_workload_process_info` to every scraper. Use local inspection where possible. Filtering remote writes still leaves that data on the endpoint and in local storage.

### Run directly on Linux

Download the archive for your architecture and `SHA256SUMS` from the [0.0.2 release](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.2). The Linux binaries are built on Debian 12 with glibc. For a host with an incompatible C library, use the container or build on that host. Live collection needs the NVIDIA driver and [NVML](https://github.com/NVIDIA/go-nvml).

```sh
# Run in the download directory. Substitute arm64 on ARM hosts.
sha256sum --ignore-missing -c SHA256SUMS
tar -xzf gpu-workload-exporter_0.0.2_linux_amd64.tar.gz
./gpu-workload-exporter --once
./gpu-workload-exporter --listen 127.0.0.1 --port 9837 --interval 5
```

To build locally, use Go 1.26 with a C compiler and run `CGO_ENABLED=1 go build -o gpu-workload-exporter ./cmd/gpu-workload-exporter` on Linux. Other platforms support the demo only. The CLI defaults to the address, port and interval above. Use `--proc` and `--passwd` to override `/proc` and `/etc/passwd`. Use `--once` for JSON with exit code 1 on incomplete collection. Run `gpu-workload-exporter --help` for all options.

## Metrics

Scrapes read the latest completed snapshot. Each device uses `gpu` (local index) and `uuid` (NVML UUID). Per-process series also carry the host `pid`. A process holding both compute and graphics contexts on the same GPU counts once. A multi-GPU process has one row per device.

| Gauge | Meaning |
| --- | --- |
| `gpu_workload_build_info` | Constant 1 with `version` and `source` (nvml or demo) |
| `gpu_workload_collector_success` | 1 on a successful poll, 0 on errors, by `collector` (nvml, procfs, optional docker) |
| `gpu_workload_last_poll_timestamp_seconds` | Unix start time of the last completed poll |
| `gpu_workload_processes` | Unique observed PIDs per GPU, including zero on an idle device |
| `gpu_workload_process_info` | Constant 1 with process and container labels |
| `gpu_workload_memory_bytes` | GPU memory attributed to this PID on this device |
| `gpu_workload_sm_utilization_ratio` | Latest available per-process SM sample in the polling window, from 0 to 1 |
| `gpu_workload_running_seconds` | Linux process age, which can exceed time using the GPU |

Only the info series adds `context`, `uid`, `username`, `process`, `container_id`, `container_name`, `image`, `image_id` and optionally `command`. Unavailable identity fields are empty. If a username cannot be resolved from the passwd file, the exporter reports the numeric UID. Docker collection is successful by default when no Docker IDs need lookup.

### Prometheus and Grafana

Merge the job in [examples/prometheus.yml](examples/prometheus.yml) into the local Prometheus. Connect both containers to the same network for service DNS, or use `127.0.0.1:9837` with host networking. Keep a unique host label in your existing `external_labels` before sending samples via `remote_write`.

To display VRAM in GiB with user and container details, run this query on a single host. When querying multiple hosts, include the unique server label in the `on` list.

```promql
gpu_workload_memory_bytes / 1024^3
  * on (job, instance, gpu, uuid, pid) group_left (username, process, container_name, image)
    gpu_workload_process_info
```

- [Local recording rules](examples/rules.yml) aggregate memory by GPU, user and image. They assume one full Prometheus per host. Prometheus Agent mode cannot evaluate local rules.
- The optional remote-write filter in the scrape example keeps per-PID series local while forwarding aggregates. This reduces series churn in central storage. Apply the filter only after verifying the recording rules.
- [Central alerts](examples/alerts.yml) cover exporter and collector failures, stale polls, graphics activity, low utilization with occupied VRAM and a sample temperature threshold. Configure notifications in Alertmanager or use the expressions in Grafana Alerting. Monitor remote-write availability separately.
- The low-activity example uses device-wide DCGM utilization with a physical `UUID` label matching the NVML UUID. It accepts the legacy percentage and newer ratio metric names. Check your [DCGM fields](https://docs.nvidia.com/datacenter/dcgm/latest/reference/dcgm-exporter-metrics.html) and adapt the labels, temperature threshold and durations to your fleet. Exclude standing inference services as needed. Alerts prompt investigation and never terminate workloads.

## Coverage and limitations

- The Linux account is the process effective UID as seen by the host. A container process may run as root regardless of who launched it. To establish the submitter, correlate your authenticated launch records with the container ID.
- The exporter samples running compute and graphics contexts. Short jobs can fall between polls. It does not keep an execution audit log. Restricted procfs mounts, PID turnover and container removal can leave partial metadata.
- Missing per-process SM or memory samples are omitted. Missing samples do not establish inactivity. Driver support varies, especially with MIG or MPS. This release reports physical GPU UUIDs and does not attribute individual MIG instances or MPS clients.
- The endpoint can remain up during driver failures. Check collector success and the poll timestamp as well as Prometheus `up`. A failed device query does not emit a zero process count.

## Development

| Directory | Responsibility |
| --- | --- |
| [cmd/gpu-workload-exporter](cmd/gpu-workload-exporter/) | CLI flags, polling and HTTP server lifecycle |
| [internal/gpu](internal/gpu/) | NVIDIA NVML device and process sampling |
| [internal/metadata](internal/metadata/) | Linux procfs, passwd and Docker metadata |
| [internal/workload](internal/workload/) | Join GPU samples and host identities into snapshots |
| [internal/metrics](internal/metrics/) | Prometheus collector and metrics handler |

```sh
go mod verify
go vet ./...
go test -race ./...
go run ./cmd/gpu-workload-exporter --demo --once
promtool check config examples/prometheus.yml
promtool check rules examples/alerts.yml
promtool test rules examples/rules.test.yml
```

The tests use NVML fixtures, temporary procfs files and a local Unix socket. Before rolling out, compare a known SSH job and a Docker job against `nvidia-smi`, the host PID owner and the container image on a real Linux GPU host.

Licensed under [Apache 2.0](LICENSE).
