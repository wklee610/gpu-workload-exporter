import http.server
import json
import os
import shlex
import socketserver
import threading
from types import SimpleNamespace

import pytest
from prometheus_client import CollectorRegistry, generate_latest
from prometheus_client.parser import text_string_to_metric_families

from gpu_workload_exporter import metadata, snapshot
from gpu_workload_exporter.gpu import Device, Process
from gpu_workload_exporter.metrics import Collector

CID = "af" * 32


@pytest.mark.parametrize(
    "cgroup,expected",
    [
        (f"0::/system.slice/docker-{CID}.scope\n", CID),
        (f"1:cpu:/docker/{CID}/tasks\n", CID),
        (f"0::/user.slice/user-1000.slice/docker-{CID}.scope", CID),
        (f"0::/other/{CID}\n", ""),
        ("1:cpu:/docker/not-an-id", ""),
    ],
)
def test_cgroup_formats(cgroup, expected):
    assert metadata.docker_id(cgroup) == expected


@pytest.fixture
def host(tmp_path):
    pid = tmp_path / "42"
    pid.mkdir()
    (tmp_path / "passwd").write_text("tester:x:1001:1001::/home/tester:/bin/sh\n")
    (tmp_path / "uptime").write_text("301.5 0")
    start_ticks = 10 * os.sysconf("SC_CLK_TCK")
    (pid / "stat").write_text("42 (strange ) name) S " + "0 " * 18 + str(start_ticks))
    (pid / "status").write_text("Name:\tworker\nUid:\t0\t1001\t0\t0\n")
    (pid / "comm").write_text('worker"foo\n')
    (pid / "cmdline").write_bytes(b'python\0a b.py\0--key=test-secret\0a"\nb\0\0')
    (pid / "cgroup").write_text(f"0::/system.slice/docker-{CID}.scope\n")
    return tmp_path


@pytest.fixture
def docker(tmp_path, monkeypatch):
    calls = []

    class Handler(http.server.BaseHTTPRequestHandler):
        def address_string(self):
            return "unix"

        def do_GET(self):
            calls.append(self.path)
            self.send_response(200)
            self.end_headers()
            self.wfile.write(
                json.dumps(
                    [
                        {
                            "Id": CID,
                            "Names": ["/job-1"],
                            "Image": "repo/model:v1",
                            "ImageID": "sha256:abc",
                            "Command": "never-include-this",
                        }
                    ]
                ).encode()
            )

    # Unix-domain socket paths are length-limited on macOS.
    monkeypatch.chdir(tmp_path)
    with socketserver.UnixStreamServer("docker.sock", Handler) as server:
        thread = threading.Thread(target=server.serve_forever, args=(0.05,), daemon=True)
        thread.start()
        try:
            yield calls
        finally:
            server.shutdown()
            thread.join()


def read(host, command=False, path="docker.sock"):
    proc = Process(42, "compute", 2**30, None)
    devices = [Device(0, "GPU-a", [proc]), Device(1, "GPU-b", [proc]), Device(2, "GPU-c", [])]
    return snapshot.poll(
        SimpleNamespace(read=lambda: (devices, [])), host, host / "passwd", path, command
    )


def render(sample, command):
    registry = CollectorRegistry()
    collector = Collector(sample, command, False)
    registry.register(collector)
    return generate_latest(registry).decode()


def test_real_unix_socket_and_multi_gpu(host, docker):
    sample = read(host, True)
    assert not any(sample.errors.values())
    assert docker == ["/containers/json"]
    row = sample.workloads[0]
    assert row.identity.username == "tester" and row.identity.uid == "1001"
    assert row.running_seconds == 291.5
    assert row.container == metadata.Container("job-1", "repo/model:v1", "sha256:abc")
    assert shlex.split(row.identity.command) == [
        "python",
        "a b.py",
        "--key=test-secret",
        'a"\nb',
        "",
    ]
    output = render(sample, True)
    assert "never-include-this" not in output
    series = [s for m in text_string_to_metric_families(output) for s in m.samples]
    info = [s for s in series if s.name == "gpu_workload_process_info"]
    assert {s.labels["uuid"] for s in info} == {"GPU-a", "GPU-b"}
    assert info[0].labels["command"] == row.identity.command
    assert any(s.name == "gpu_workload_processes" and s.value == 0 for s in series)
    assert not any(s.name == "gpu_workload_sm_utilization_ratio" for s in series)


def test_no_command_read_by_default_and_socket_failure(host):
    sample = read(host, False, str(host / "missing.sock"))
    assert sample.errors["docker"] and not sample.errors["procfs"]
    assert sample.workloads[0].identity.command == ""
    output = render(sample, False)
    assert CID in output and 'username="tester"' in output
    assert "test-secret" not in output and "command=" not in output
    (host / "42" / "cmdline").unlink()
    assert not any(read(host, path=None).errors.values())
    assert read(host, command=True, path=None).errors["procfs"]


def test_disappearing_and_reused_pid(host, monkeypatch):
    starts = iter([10, 20])
    monkeypatch.setattr(metadata, "_start_ticks", lambda _: next(starts))
    assert metadata.read_identity(host, 42, {}, True) == (metadata.Identity(), False)


def test_missing_pid_and_passwd(host):
    (host / "42" / "stat").unlink()
    (host / "passwd").unlink()
    sample = read(host, path=None)
    assert sample.errors["procfs"]
    assert sample.workloads[0].identity == metadata.Identity()
    assert sample.workloads[0].process.memory_bytes == 2**30


def test_uid_fallback(host):
    user, ok = metadata.read_identity(host, 42, {}, False)
    assert ok and user.username == "1001"
