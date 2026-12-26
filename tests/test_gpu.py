from types import SimpleNamespace

import pynvml as nv
import pytest

from gpu_workload_exporter import gpu


@pytest.fixture
def reader(monkeypatch):
    monkeypatch.setattr(gpu, "time", lambda: 10)
    monkeypatch.setattr(nv, "nvmlInit", lambda: None)
    monkeypatch.setattr(nv, "nvmlShutdown", lambda: None)
    monkeypatch.setattr(nv, "nvmlDeviceGetCount", lambda: 1)
    monkeypatch.setattr(nv, "nvmlDeviceGetHandleByIndex", lambda i: i)
    monkeypatch.setattr(nv, "nvmlDeviceGetUUID", lambda i: f"GPU-{i}")
    monkeypatch.setattr(nv, "nvmlDeviceGetComputeRunningProcesses", lambda _: [])
    monkeypatch.setattr(nv, "nvmlDeviceGetGraphicsRunningProcesses", lambda _: [])
    monkeypatch.setattr(nv, "nvmlDeviceGetProcessUtilization", lambda *_: [])
    return gpu.Nvidia(5)


def test_deduplication_and_fresh_samples(reader, monkeypatch):
    shared = SimpleNamespace(pid=100, usedGpuMemory=128)
    graphics = SimpleNamespace(pid=101, usedGpuMemory=None)
    monkeypatch.setattr(nv, "nvmlDeviceGetComputeRunningProcesses", lambda _: [shared])
    monkeypatch.setattr(nv, "nvmlDeviceGetGraphicsRunningProcesses", lambda _: [shared, graphics])

    def samples(handle, since):
        assert since == 5_000_000
        return [
            SimpleNamespace(pid=100, timeStamp=8_000_000, smUtil=67),
            SimpleNamespace(pid=100, timeStamp=6_000_000, smUtil=80),
            SimpleNamespace(pid=101, timeStamp=5_000_000, smUtil=15),
            SimpleNamespace(pid=101, timeStamp=7_000_000, smUtil=2**32 - 1),
        ]

    monkeypatch.setattr(nv, "nvmlDeviceGetProcessUtilization", samples)
    devices, errors = reader.read()
    assert not errors
    assert devices[0].processes == [
        gpu.Process(100, "compute+graphics", 128, 0.67),
        gpu.Process(101, "graphics", None, None),
    ]


def test_unsupported_utilization_and_failed_sibling_gpu(reader, monkeypatch):
    def unsupported(*args):
        raise nv.NVMLError_NotSupported()

    def compute(handle):
        if handle == 1:
            raise nv.NVMLError_GpuIsLost()
        return [SimpleNamespace(pid=12, usedGpuMemory=2**64 - 1)]

    monkeypatch.setattr(nv, "nvmlDeviceGetCount", lambda: 2)
    monkeypatch.setattr(nv, "nvmlDeviceGetComputeRunningProcesses", compute)
    monkeypatch.setattr(nv, "nvmlDeviceGetGraphicsRunningProcesses", unsupported)
    monkeypatch.setattr(nv, "nvmlDeviceGetProcessUtilization", unsupported)
    devices, errors = reader.read()
    assert "GPU 1" in errors[0]
    assert devices == [gpu.Device(0, "GPU-0", [gpu.Process(12, "compute", None, None)])]


def test_init_failure_and_recovery(reader, monkeypatch):
    def missing():
        raise nv.NVMLError_LibraryNotFound()

    monkeypatch.setattr(nv, "nvmlInit", missing)
    devices, errors = reader.read()
    assert errors and not devices
    monkeypatch.setattr(nv, "nvmlInit", lambda: None)
    assert reader.read() == ([gpu.Device(0, "GPU-0", [])], [])
    reader.close()
    assert not reader.initialized
