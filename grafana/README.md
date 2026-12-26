# NVIDIA GPU Workloads

[Grafana.com JSON · ID 26296](https://grafana.com/api/dashboards/26296/revisions/latest/download) · [Repository JSON](https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/charts/gpu-workload-exporter/dashboards/gpu-workloads.json) · [Helm configuration](../charts/gpu-workload-exporter/README.md)

![Grafana dashboard rendered with simulated telemetry from four sample hosts](preview.png)

The preview uses synthetic data. All panels use built-in Grafana visualizations and a Prometheus data source.

1. Scrape GPU Workload Exporter with Prometheus. Add DCGM Exporter for the optional temperature panel.
2. Open **Dashboards → New → Import** in Grafana. Enter **26296** and click **Load**, or upload the JSON file. Select Prometheus and click **Import**.
3. Select a job, host and GPU. If every local Prometheus uses the same target name, set the hidden constant `host_label` under **Dashboard settings → Variables** to your unique server label, such as `hostname`. Preserve that label on the per-host recording rules when sending data upstream.

The VRAM panels accept raw per-process series or the aggregated memory series from [the recording rules](../examples/rules.yml). The workload table and SM panels require per-PID data. If you filter those metrics out of central storage, use a local Prometheus for process detail. A dash means a sample is unavailable.

The command column only appears when the exporter explicitly exposes the `command` label. Avoid enabling it on shared dashboards. The effective UID may be different from the user who started a container.

For a provisioned dashboard, replace `${DS_PROMETHEUS}` with the actual Prometheus data source UID, or use the chart's `dashboard.datasourceUid` option. Tested on Grafana 12.3.1 and Prometheus 3.5.0.
