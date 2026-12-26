"""NVML access. A PID can own compute and graphics contexts on the same device."""

from dataclasses import dataclass
from time import time

import pynvml as nv


@dataclass(frozen=True)
class Process:
    pid: int
    context: str
    memory_bytes: int | None
    sm_ratio: float | None


@dataclass(frozen=True)
class Device:
    index: int
    uuid: str
    processes: list[Process]


def _utilization(handle, since_us: int) -> dict[int, float]:
    """NVML returns timestamped samples only on supported devices. Missing != idle."""
    try:
        samples = nv.nvmlDeviceGetProcessUtilization(handle, since_us)
    except nv.NVMLError:
        return {}

    latest = {}
    for sample in samples:
        if sample.timeStamp <= since_us or not 0 <= sample.smUtil <= 100:
            continue
        if sample.pid not in latest or sample.timeStamp > latest[sample.pid].timeStamp:
            latest[sample.pid] = sample
    return {pid: sample.smUtil / 100 for pid, sample in latest.items()}


def _processes(handle, since_us: int) -> list[Process]:
    memory = {}
    kinds = {}
    for kind, query in (
        ("compute", nv.nvmlDeviceGetComputeRunningProcesses),
        ("graphics", nv.nvmlDeviceGetGraphicsRunningProcesses),
    ):
        try:
            rows = query(handle)
        except nv.NVMLError_NotSupported:
            if kind == "graphics":
                continue
            raise
        for row in rows:
            kinds.setdefault(row.pid, set()).add(kind)
            value = row.usedGpuMemory
            if value is not None and value != 2**64 - 1:
                # NVML reports the same total memory for both context types.
                memory[row.pid] = max(memory.get(row.pid, 0), value)

    sm = _utilization(handle, since_us) if kinds else {}
    return [
        Process(pid, "+".join(sorted(context)), memory.get(pid), sm.get(pid))
        for pid, context in sorted(kinds.items())
    ]


class Nvidia:
    def __init__(self, interval: float):
        self.interval = interval
        self.initialized = False

    def read(self) -> tuple[list[Device], list[str]]:
        devices, errors = [], []
        since_us = int((time() - self.interval) * 1_000_000)
        try:
            if not self.initialized:
                nv.nvmlInit()
                self.initialized = True
            count = nv.nvmlDeviceGetCount()
        except nv.NVMLError as exc:
            self.close()
            return [], [f"NVML: {exc}"]

        if count == 0:
            errors.append("NVML: no visible devices")
        for index in range(count):
            try:
                handle = nv.nvmlDeviceGetHandleByIndex(index)
                uuid = nv.nvmlDeviceGetUUID(handle)
                devices.append(Device(index, uuid, _processes(handle, since_us)))
            except nv.NVMLError as exc:
                errors.append(f"GPU {index}: {exc}")
        return devices, errors

    def close(self):
        if self.initialized:
            self.initialized = False
            try:
                nv.nvmlShutdown()
            except nv.NVMLError:
                pass
