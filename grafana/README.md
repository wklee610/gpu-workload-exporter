# NVIDIA GPU Workloads

[Dashboard JSON with initiators](https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/charts/gpu-workload-exporter/dashboards/gpu-workloads.json) · [Helm configuration](../charts/gpu-workload-exporter/README.md)

![Grafana dashboard rendered with simulated telemetry from four sample hosts](preview.png)

The preview uses synthetic data. All panels use built-in Grafana visualizations and a Prometheus data source.

1. Scrape GPU Workload Exporter with Prometheus. Add DCGM Exporter for the optional temperature panel.
2. Open **Dashboards → New → Import** in Grafana. Upload the dashboard JSON linked above. Select Prometheus and click **Import**.
3. Select a job, host and GPU. If every local Prometheus uses the same target name, set the hidden constant `host_label` under **Dashboard settings → Variables** to your unique server label, such as `hostname`. Preserve that label on the per-host recording rules when sending data upstream.

The VRAM panels accept raw per-process series or the aggregated memory series from [the recording rules](../examples/rules.yml). The workload table and SM panels require per-PID data. If you filter those metrics out of central storage, use a local Prometheus for process detail. A dash means a sample is unavailable.

With exporter 0.0.3, **Username** shows the effective account, while **Initiator** and **Source** show attribution from the host login UID or a user-supplied Docker label. **Login UID** is the numeric audit login UID when available. For recognized Docker containers only the owner label can supply the initiator. A missing initiator is excluded from the initiator count and memory chart. The username and total memory panels still include that workload.

Grafana.com dashboard **26296** revision 1 has the original ten panels. To update an existing copy, import the repository JSON or use the dashboard in Helm chart 0.0.3. When sending only aggregates, install the updated [recording rules](../examples/rules.yml) on each host to forward `gpu_workload:initiator_memory_bytes:sum`. The new panels can also query raw per-process series directly.

The command column only appears when the exporter explicitly exposes the `command` label. Avoid enabling it on shared dashboards. The effective UID may be different from the user who started a container.

For a provisioned dashboard, replace `${DS_PROMETHEUS}` with the actual Prometheus data source UID, or use the chart's `dashboard.datasourceUid` option. Tested on Grafana 12.3.1 and Prometheus 3.5.0.
