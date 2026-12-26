# GPU Workload Exporter

**[English](README.md)** | [한국어](README.ko.md)

[![License](https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square)](LICENSE)
[![Release](https://img.shields.io/github/v/release/wklee610/gpu-workload-exporter?style=flat-square)](https://github.com/wklee610/gpu-workload-exporter/releases/latest)
[![Release downloads](https://img.shields.io/github/downloads/wklee610/gpu-workload-exporter/total?style=flat-square&logo=github)](https://github.com/wklee610/gpu-workload-exporter/releases)
[![Docker pulls](https://img.shields.io/docker/pulls/wklee610/gpu-workload-exporter?style=flat-square&logo=docker&logoColor=white)](https://hub.docker.com/r/wklee610/gpu-workload-exporter)
[![GPU metrics dashboard imports](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fgrafana.com%2Fapi%2Fdashboards%2F26296&query=%24.downloads&label=gpu%20metrics%20dashboard&suffix=%20imports&color=F46800&logo=grafana&logoColor=white&style=flat-square&cacheSeconds=300)](grafana/)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/gpu-workload-exporter&style=flat-square)](https://artifacthub.io/packages/helm/gpu-workload-exporter/gpu-workload-exporter)

GPU Workload Exporter shows **which Linux users and processes are using each NVIDIA GPU**. It pairs GPU memory and activity with host PIDs and optional Docker image details, so you can investigate a busy GPU from Prometheus or Grafana.

[Dashboard](#grafana-dashboard) · [Metrics](#metrics) · [Prometheus and alerts](#prometheus-and-alerts) · [Deployment](#deployment) · [Limitations](#limitations) · [Development](#development) · [Changelog](CHANGELOG.md)

## How it works

Run one exporter on each Linux GPU host. Every five seconds by default, it joins NVIDIA NVML samples with Linux process data. Prometheus reads the latest completed snapshot at `/metrics`. Keep DCGM Exporter alongside it for device temperature and overall utilization.

| Source | What you can see |
| --- | --- |
| NVIDIA NVML | GPU UUID, compute or graphics context, memory and available per-process SM utilization |
| Linux procfs and passwd | Host PID, effective UID, username, process name and age, optional command line |
| Docker | Container ID from cgroups, plus container name, image reference and image ID when Docker API access is enabled |

### Username and initiator

`username` is the effective Linux account running the process. `initiator` identifies the login account or the reported Docker owner. A training process running under `sudo` might show `username="root"` and `initiator="alice"`.

| Source | How the initiator is resolved |
| --- | --- |
| **loginuid** | For host processes, map `/proc/<pid>/loginuid` through the host passwd file. Keep the numeric UID when a name is unavailable. UID 0 is valid. |
| **docker_label** | For recognized Docker containers, read the selected label (default `gpu.owner`) with [Docker metadata enabled](#include-docker-names-and-images). Treat the value as self-reported. |
| **unknown** | Leave `initiator` empty when the login UID is missing or unset (4294967295), or when the container has no usable owner label. A daemon login UID never identifies a Docker submitter. |

## Grafana dashboard

[![Grafana dashboard showing GPU usage by user, process and host with simulated data](grafana/preview.png)](grafana/)

In Grafana, open **Dashboards → New → Import**, upload the [dashboard JSON](https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/charts/gpu-workload-exporter/dashboards/gpu-workloads.json), then select Prometheus. For the initiator panels, use this file or the Helm chart. Grafana.com ID **26296** revision 1 contains the earlier layout. The preview uses simulated data from four hosts. The temperature panel needs DCGM Exporter.

The **Running workloads** table separates **Username**, **Initiator**, **Source** and **Login UID**. Compare **VRAM by username** with **VRAM by initiator**. Only known initiators contribute to the latter. For an existing installation, re-import the dashboard and update the [recording rules](examples/rules.yml) if you forward only aggregates.

If several hosts share the same `instance` value, set `host_label` in **Dashboard settings → Variables** to the name of your unique server label, such as `hostname`. See the [dashboard notes](grafana/) for panel requirements.

## Metrics

Scrapes read the latest completed snapshot. Each device uses `gpu` (local index) and `uuid` (NVML UUID). Per-process series also carry the host `pid`. A process holding both compute and graphics contexts on the same GPU counts once. A multi-GPU process has one row per device.

| Gauge | Meaning |
| --- | --- |
| `gpu_workload_build_info` | Constant 1 with `version` and `source` (nvml or demo) |
| `gpu_workload_collector_success` | 1 on a successful poll, 0 on errors, by `collector` (nvml, procfs, optional docker) |
| `gpu_workload_last_poll_timestamp_seconds` | Unix start time of the last completed poll |
| `gpu_workload_processes` | Unique observed PIDs per GPU, including zero on an idle device |
| `gpu_workload_process_info` | Constant 1 with process and container labels |
| `gpu_workload_memory_bytes` | GPU memory attributed to this PID on this device, in bytes |
| `gpu_workload_sm_utilization_ratio` | Latest available per-process SM sample in the polling window, from 0 to 1 |
| `gpu_workload_running_seconds` | Linux process age, which can exceed time using the GPU |

Only the info series adds `context`, `uid`, `username`, `loginuid`, `initiator`, `initiator_source`, `process`, `container_id`, `container_name`, `image`, `image_id` and optionally `command`. Unavailable identity fields are empty. If a username cannot be resolved from the passwd file, the exporter reports the numeric UID. Docker collection is successful by default when no Docker IDs need lookup.

## Prometheus and alerts

1. Add the [scrape job](examples/prometheus.yml) to each host's Prometheus. Use `gpu-workload-exporter:9837` on a shared Docker network or `127.0.0.1:9837` with host networking.
2. Load the [recording rules](examples/rules.yml) locally to aggregate memory by GPU, user and image. These rules assume one Prometheus per host. Prometheus Agent mode cannot evaluate them.
3. Keep a unique server label in `external_labels` for `remote_write`. Once you verify the aggregates, the optional `write_relabel_configs` example lets you keep per-PID series local to reduce churn. The process table and SM panels then require a local data source.
4. Review the [central alert rules](examples/alerts.yml) and route notifications through Alertmanager, or use the expressions in Grafana Alerting. Monitor `remote_write` health separately.

### GPU memory by process

This query shows GiB per process with user and image labels. For a central query, add the unique server label to the `on` list if `instance` is shared.

```promql
gpu_workload_memory_bytes / 1024^3
  * on (job, instance, gpu, uuid, pid) group_left (username, initiator, initiator_source, process, container_name, image)
    gpu_workload_process_info
```

### What triggers a review?

The examples flag failed scrapes, collector errors, stale data and sustained graphics activity. The two rules below use [DCGM metrics](https://docs.nvidia.com/datacenter/dcgm/latest/reference/dcgm-exporter-metrics.html). The low-activity rule matches the physical GPU's DCGM `UUID` to its NVML `uuid` and accepts either percentage or ratio utilization.

| Example | Condition | Duration |
| --- | --- | --- |
| Low activity | At least 8 GiB allocated while device utilization stays below 5% | 1 hour |
| High temperature | GPU temperature reaches 80 °C or higher | 5 minutes |

Adjust thresholds for each GPU model and exclude workloads expected to wait, such as persistent inference services. These alerts prompt investigation. They never stop processes.

## Deployment

The [Docker image](https://hub.docker.com/r/wklee610/gpu-workload-exporter/tags) and [release binaries](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.3) support Linux AMD64 and ARM64. Use [Docker Compose](#deploy-on-an-nvidia-host), a [Linux binary](#run-directly-on-linux) or [Helm](#install-with-helm).

### Try it without a GPU

The first `docker run` prints a JSON snapshot with two synthetic processes. The second serves [sample metrics](http://127.0.0.1:9837/metrics). Demo mode skips host and driver access.

```sh
docker pull wklee610/gpu-workload-exporter:0.0.3
docker run --rm wklee610/gpu-workload-exporter:0.0.3 --demo --once
docker run --rm -p 127.0.0.1:9837:9837 wklee610/gpu-workload-exporter:0.0.3 --demo --listen 0.0.0.0
```

### Deploy on an NVIDIA host

Check that `nvidia-smi` works on Linux. Install the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html) and Docker Compose 2.30 or newer, then run from the repository root.

```sh
docker compose up -d --build
curl -fsS http://127.0.0.1:9837/metrics
```

The [Compose service](compose.yaml) uses the host PID and cgroup namespaces, mounts the host passwd file read-only and publishes the port on loopback. It runs as UID 65534 with a read-only root filesystem and no Linux capabilities. Restrict network access to trusted clients. The exporter has no built-in authentication or TLS.

#### Include Docker names and images

The base service reads container IDs from cgroup v1 and v2 paths. Set `--docker-socket` to a Unix socket for image lookup. The exporter lists running containers once per poll when it finds Docker IDs.

**Docker socket access is highly privileged.** Even a read-only mount permits API writes. Prefer a proxy restricted to `GET /containers/json`. On a trusted host with rootful Docker, this [Compose overlay](compose.docker.yaml) grants direct daemon access.

```sh
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose -f compose.yaml -f compose.docker.yaml up -d --build
```

Specify the owner on the **GPU workload container** when creating it. The example assumes `IMAGE` names your GPU image.

```sh
docker run --gpus all --label "gpu.owner=$(id -un)" "$IMAGE"
```

Use `--docker-owner-label=team.owner` on the exporter or set `GPU_OWNER_LABEL=team.owner` for the Compose overlay to select a different key. An empty value disables owner lookup. Only the selected value is exposed. Use a short account name (up to 128 characters, no spaces). Existing containers need to be recreated to change their labels. A label cannot verify who later ran `docker exec`.

#### Inspect full commands on demand

With the overlay running, request a single local JSON snapshot. Omit `--docker-socket` for the base service. This leaves the running exporter configuration unchanged.

```sh
docker compose exec -T gpu-workload-exporter gpu-workload-exporter \
  --once --include-command --passwd /host/etc/passwd \
  --docker-socket /var/run/docker.sock
```

**Command lines can contain credentials.** Collection is off by default. Enabling `--include-command` on the server exposes unredacted arguments in the `command` label of `gpu_workload_process_info`. Filtering remote writes still leaves this information on the endpoint and in local Prometheus storage.

### Run directly on Linux

Download the archive for your architecture and `SHA256SUMS` from the [release](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.3). Run these commands in the download directory, replacing `amd64` with `arm64` as needed.

```sh
sha256sum --ignore-missing -c SHA256SUMS
tar -xzf gpu-workload-exporter_0.0.3_linux_amd64.tar.gz
./gpu-workload-exporter --once
./gpu-workload-exporter --listen 127.0.0.1 --port 9837 --interval 5
```

Live collection needs the NVIDIA driver and [NVML](https://github.com/NVIDIA/go-nvml). The binaries use glibc from Debian 12. If your system is incompatible, use the image or build locally. Override the default paths with `--proc` and `--passwd`. The `--once` option exits with code 1 for incomplete collection. See `--help` for all flags.

### Install with Helm

The [chart](charts/gpu-workload-exporter/) deploys a DaemonSet and a headless Service on port 9837. Check that your NVIDIA runtime exposes NVML, then verify the node labels with `kubectl get nodes -L nvidia.com/gpu.present`. GPU nodes should have `nvidia.com/gpu.present=true`.

```sh
helm repo add gwe https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/helm-repo
helm repo update gwe
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.3 \
  --namespace monitoring --create-namespace
kubectl -n monitoring get daemonset,pods -l app.kubernetes.io/instance=gwe
```

The namespace must allow `hostPID` and a read-only host `/etc/passwd` mount. The chart does not mount a Docker socket or resolve containerd images or Kubernetes submitters. See the [ServiceMonitor and Grafana sidecar example](charts/gpu-workload-exporter/README.md#prometheus-operator-and-grafana) to enable either integration.

## Limitations

- **Identity** comes from the effective Linux UID. A container may run as root. Login UID depends on host login configuration. Docker labels can be supplied by users or inherited from an image. Verify attribution against authenticated launch records before acting.
- **Commands** reflect the current arguments in `/proc/<pid>/cmdline` with shell quoting. Processes can rewrite them. Notebook cells and shell history are outside this view.
- **Sampling** can miss short jobs. Restricted procfs access, PID reuse and container removal can leave incomplete metadata. The exporter keeps no execution audit log.
- **Missing samples** for SM or memory are omitted. A missing value does not establish inactivity. Driver support varies with MIG and MPS. The exporter reports physical GPU UUIDs without attributing individual MIG instances or MPS clients.
- **Collector health** can degrade while the HTTP endpoint stays up. Check collector success and the poll timestamp alongside Prometheus `up`. A failed device query omits the process count for that GPU.

## Development

| Directory | Responsibility |
| --- | --- |
| [cmd/gpu-workload-exporter](cmd/gpu-workload-exporter/) | CLI flags, polling and HTTP server lifecycle |
| [internal/gpu](internal/gpu/) | NVIDIA NVML device and process sampling |
| [internal/metadata](internal/metadata/) | Linux procfs, passwd and Docker metadata |
| [internal/workload](internal/workload/) | Join GPU samples and host identities into snapshots |
| [internal/metrics](internal/metrics/) | Prometheus collector and metrics handler |

Build from the repository root with Go 1.26 and a C compiler on Linux, or use Docker. Other platforms support demo mode only.

```sh
CGO_ENABLED=1 go build -o gpu-workload-exporter ./cmd/gpu-workload-exporter
docker build -t gpu-workload-exporter:0.0.3 .
docker run --rm gpu-workload-exporter:0.0.3 --demo --once --include-command
```

The tests use NVML fixtures, temporary procfs files and a local Unix socket. Use `promtool` to validate the Prometheus examples.

```sh
go mod verify
go vet ./...
go test -race ./...
go run ./cmd/gpu-workload-exporter --demo --once
promtool check config examples/prometheus.yml
promtool check rules examples/alerts.yml
promtool test rules examples/rules.test.yml
```

Before rolling out, compare a known SSH job and a Docker job with `nvidia-smi`, the host PID owner and the container image on an NVIDIA host.

## License

[Apache License 2.0](LICENSE).
