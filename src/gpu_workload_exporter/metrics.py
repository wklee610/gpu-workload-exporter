from collections import Counter

from prometheus_client.core import GaugeMetricFamily

from . import __version__
from .snapshot import Snapshot


def gauge(name, help_text, labels=()):
    return GaugeMetricFamily("gpu_workload_" + name, help_text, labels=labels)


class Collector:
    def __init__(self, snapshot: Snapshot, include_command: bool, demo: bool):
        self.snapshot = snapshot
        self.include_command = include_command
        self.demo = demo

    def collect(self):
        snap = self.snapshot
        build = gauge("build_info", "Exporter version and data source.", ["version", "source"])
        build.add_metric([__version__, "demo" if self.demo else "nvml"], 1)
        yield build

        last = gauge(
            "last_poll_timestamp_seconds", "Unix time when the latest completed poll started."
        )
        last.add_metric([], snap.timestamp)
        yield last

        health = gauge(
            "collector_success", "Whether collection completed without errors.", ["collector"]
        )
        for collector, errors in snap.errors.items():
            health.add_metric([collector], int(not errors))
        yield health

        device = ["gpu", "uuid"]
        count = gauge("processes", "Unique GPU processes per device.", device)
        counts = Counter(w.uuid for w in snap.workloads)
        for uuid, index in snap.devices.items():
            count.add_metric([str(index), uuid], counts[uuid])
        yield count

        key = device + ["pid"]
        fields = [
            "context",
            "uid",
            "username",
            "process",
            "container_id",
            "container_name",
            "image",
            "image_id",
        ]
        if self.include_command:
            fields.append("command")
        info = gauge(
            "process_info", "Linux and container identity of the GPU process.", key + fields
        )
        memory = gauge("memory_bytes", "GPU memory attributed to the process, in bytes.", key)
        sm = gauge("sm_utilization_ratio", "Latest measured SM utilization from zero to one.", key)
        running = gauge("running_seconds", "Linux process age, in seconds.", key)
        for row in snap.workloads:
            process, user, container = row.process, row.identity, row.container
            labels = [str(row.gpu), row.uuid, str(process.pid)]
            details = [
                process.context,
                user.uid,
                user.username,
                user.process,
                user.container_id,
                container.name if container else "",
                container.image if container else "",
                container.image_id if container else "",
            ]
            if self.include_command:
                details.append(user.command)
            info.add_metric(labels + details, 1)
            for metric, value in (
                (memory, process.memory_bytes),
                (sm, process.sm_ratio),
                (running, row.running_seconds),
            ):
                if value is not None:
                    metric.add_metric(labels, value)
        yield from (info, memory, sm, running)
