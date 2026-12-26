"""One coherent, immutable-by-convention sample for all concurrent scrapes."""

import http.client
import os
import time
from dataclasses import dataclass
from pathlib import Path

from .gpu import Nvidia, Process
from .metadata import Container, Identity, docker_containers, passwd_names, read_identity


@dataclass(frozen=True)
class Workload:
    gpu: int
    uuid: str
    process: Process
    identity: Identity
    container: Container | None
    running_seconds: float | None


@dataclass(frozen=True)
class Snapshot:
    timestamp: float
    # Include devices with zero processes, omit devices whose queries failed.
    devices: dict[str, int]
    workloads: list[Workload]
    errors: dict[str, list[str]]


def poll(
    nvidia: Nvidia,
    proc: Path,
    passwd: Path,
    docker_socket: str | None,
    include_command: bool,
) -> Snapshot:
    timestamp = time.time()
    devices, failures = nvidia.read()
    errors = {"nvml": failures, "procfs": []}

    try:
        users = passwd_names(passwd)
    except OSError:
        users = {}
        errors["procfs"].append("passwd unavailable")

    identities = {}
    for device in devices:
        for process in device.processes:
            pid = process.pid
            if pid not in identities:
                identities[pid], ok = read_identity(proc, pid, users, include_command)
                if not ok:
                    errors["procfs"].append(f"incomplete metadata for PID {pid}")

    try:
        uptime = float((proc / "uptime").read_text().split()[0])
    except (OSError, IndexError, ValueError):
        uptime = None
        errors["procfs"].append("uptime unavailable")
    ticks = os.sysconf("SC_CLK_TCK")

    containers = {}
    if docker_socket:
        errors["docker"] = []
        wanted = {item.container_id for item in identities.values() if item.container_id}
        if wanted:
            try:
                containers = docker_containers(docker_socket)
                if wanted.difference(containers):
                    errors["docker"].append("container metadata incomplete")
            except (
                OSError,
                http.client.HTTPException,
                ValueError,
                KeyError,
                TypeError,
                AttributeError,
            ) as exc:
                errors["docker"].append(f"container list failed ({type(exc).__name__})")

    rows = []
    for device in devices:
        for process in device.processes:
            identity = identities[process.pid]
            seconds = None
            if uptime is not None and identity.start_ticks is not None:
                seconds = max(0, uptime - identity.start_ticks / ticks)
            container = containers.get(identity.container_id)
            rows.append(Workload(device.index, device.uuid, process, identity, container, seconds))
    return Snapshot(timestamp, {d.uuid: d.index for d in devices}, rows, errors)


def demo(include_command: bool) -> Snapshot:
    uuid = "GPU-demo"
    host = Identity("1000", "alice", "python", command="python train.py" if include_command else "")
    docker = Identity(
        "0",
        "root",
        "python",
        "a" * 64,
        command="python serve.py --port 8000" if include_command else "",
    )
    image = Container("inference", "example/inference:v1", "sha256:" + "b" * 64)
    return Snapshot(
        time.time(),
        {uuid: 0},
        [
            Workload(0, uuid, Process(101, "compute", 8 * 1024**3, 0.86), host, None, 600),
            Workload(0, uuid, Process(102, "compute", 4 * 1024**3, None), docker, image, 7200),
        ],
        {"nvml": [], "procfs": [], "docker": []},
    )
