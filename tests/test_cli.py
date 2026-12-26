import json

import pytest
from prometheus_client import CollectorRegistry, generate_latest

from gpu_workload_exporter import cli
from gpu_workload_exporter.metrics import Collector
from gpu_workload_exporter.snapshot import Snapshot, demo


def test_once_json_and_command_opt_in(capsys):
    assert cli.main(["--demo", "--once"]) == 0
    safe = json.loads(capsys.readouterr().out)
    assert safe["workloads"][0]["identity"]["command"] == ""
    assert cli.main(["--demo", "--once", "--include-command"]) == 0
    full = json.loads(capsys.readouterr().out)
    assert full["workloads"][0]["identity"]["command"] == "python train.py"
    assert full["workloads"][1]["container"]["image"] == "example/inference:v1"


def test_once_incomplete_snapshot(capsys, monkeypatch):
    sample = Snapshot(100, {}, [], {"nvml": ["missing driver"]})
    monkeypatch.setattr(cli, "poll", lambda *_: sample)
    assert cli.main(["--once"]) == 1
    assert json.loads(capsys.readouterr().out)["errors"] == sample.errors


@pytest.mark.parametrize("args", [["--interval", "0"], ["--interval", "nan"], ["--port", "70000"]])
def test_invalid_settings(args):
    with pytest.raises(SystemExit) as exc:
        cli.arguments(args)
    assert exc.value.code == 2


def test_snapshot_replacement_removes_stale_pids():
    collector = Collector(demo(True), False, True)
    registry = CollectorRegistry()
    registry.register(collector)
    output = generate_latest(registry)
    assert b'pid="101"' in output and b"command=" not in output
    collector.snapshot = Snapshot(200, {}, [], {"nvml": ["missing driver"]})
    output = generate_latest(registry)
    assert b'pid="101"' not in output and b"gpu_workload_processes{" not in output
    assert b'gpu_workload_collector_success{collector="nvml"} 0.0' in output
