# GPU Workload Exporter

Monitor per-process NVIDIA GPU memory, SM utilization, Linux accounts and process age with Prometheus and Grafana. This chart installs one exporter per selected node and a headless Service on port 9837.

## Before installing

Use Linux GPU nodes with NVIDIA drivers and an NVIDIA runtime configured to expose NVML when `NVIDIA_VISIBLE_DEVICES=all`. Set `runtimeClassName` if your cluster needs an explicit runtime class. The chart does not reserve GPU resources. Confirm that the default selector `nvidia.com/gpu.present=true` matches your nodes.

The exporter uses the host PID namespace and a read-only host passwd file. It runs as UID 65534 with no service-account token, Linux capabilities or Docker socket. The namespace must permit host PID access and the hostPath mount. Only allow trusted monitoring clients to reach the metrics port.

## Install

```sh
helm repo add gwe https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/helm-repo
helm repo update gwe
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.3
```

To check a running pod, forward its port with `kubectl port-forward service/gwe-gpu-workload-exporter 9837:9837` and open `http://localhost:9837/metrics`. Check `gpu_workload_collector_success{collector="nvml"}` on each selected node. A responsive HTTP endpoint alone does not guarantee that NVML is visible.

## Prometheus Operator and Grafana

The default pod annotations work with annotation-based discovery. For Prometheus Operator, install its CRDs first and enable the ServiceMonitor. The chart then omits the three Prometheus scrape annotations to prevent duplicate collection. Set the release label to match your Prometheus selector. The monitor adds a `node` label and uses `gpu-workload-exporter` as the job label.

```sh
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.3 \
  --namespace monitoring --create-namespace \
  --set serviceMonitor.enabled=true \
  --set-string serviceMonitor.labels.release=kube-prometheus-stack \
  --set dashboard.enabled=true \
  --set-string dashboard.datasourceUid=prometheus
```

Substitute your actual Prometheus data source UID. Without a dashboard sidecar, leave the dashboard option disabled and import Grafana dashboard **26296**. Use `kubectl -n monitoring get daemonset,pods,servicemonitor` to check the install. A DaemonSet with zero desired pods usually means the node labels do not match. Uninstall this example with `helm uninstall gwe -n monitoring`.

## Configuration

| Value | Default | Purpose |
| --- | --- | --- |
| `image.tag` | `0.0.3` | Docker Hub version for linux/amd64 and linux/arm64 |
| `runtimeClassName` | empty | Optional GPU runtime class |
| `nodeSelector` | Linux, NVIDIA GPU present | Select the GPU nodes to monitor |
| `intervalSeconds` | 5 | NVML polling interval |
| `includeCommand` | false | Expose unredacted arguments that can contain secrets |
| `podAnnotations` | Prometheus discovery | Adapt to your scrape configuration |
| `serviceMonitor.enabled` | false | Create a Prometheus Operator ServiceMonitor |
| `serviceMonitor.interval` | 15s | Prometheus scrape interval |
| `serviceMonitor.labels` | {} | Extra labels used by the Prometheus selector |
| `dashboard.enabled` | false | Install a ConfigMap for the Grafana dashboard sidecar |
| `dashboard.datasourceUid` | empty | Required when enabling the dashboard |
| `dashboard.labels` | `grafana_dashboard: "1"` | Select ConfigMaps watched by the sidecar |

The dashboard sidecar must watch the release namespace. Configure Prometheus to scrape every pod endpoint individually. The optional temperature chart needs DCGM Exporter with matching physical UUIDs.

The dashboard compares the effective Linux account (`username`) with the reported `initiator`. A host login UID may be unavailable on services and pods. Unknown initiators remain empty. The default chart has no Docker socket and performs no Docker label lookup. Kubernetes pod ownership and containerd image metadata are outside this chart's scope. For Docker Engine image lookup, see the [standalone Docker guide](https://github.com/wklee610/gpu-workload-exporter#deploy-on-an-nvidia-host).

Licensed under Apache-2.0.
