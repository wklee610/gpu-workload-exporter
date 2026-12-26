import argparse
import json
import logging
import math
import signal
import threading
from dataclasses import asdict
from pathlib import Path

from prometheus_client import CollectorRegistry, start_http_server

from . import __version__
from .gpu import Nvidia
from .metrics import Collector
from .snapshot import demo, poll

logger = logging.getLogger(__name__)


def arguments(argv):
    parser = argparse.ArgumentParser(description="Export per-process NVIDIA GPU metrics.")
    parser.add_argument("--version", action="version", version=__version__)
    parser.add_argument("--listen", default="127.0.0.1", help="Bind address (default 127.0.0.1)")
    parser.add_argument("--port", type=int, default=9837)
    parser.add_argument("--interval", type=float, default=5, help="Polling period in seconds")
    parser.add_argument("--proc", type=Path, default=Path("/proc"))
    parser.add_argument("--passwd", type=Path, default=Path("/etc/passwd"))
    parser.add_argument(
        "--docker-socket", help="Opt into Docker image lookup over this Unix socket"
    )
    parser.add_argument(
        "--include-command", action="store_true", help="Expose full unredacted argv in the output"
    )
    parser.add_argument("--once", action="store_true", help="Print one JSON snapshot and exit")
    parser.add_argument(
        "--demo", action="store_true", help="Use synthetic data without reading host or GPU state"
    )
    args = parser.parse_args(argv)
    if not math.isfinite(args.interval) or args.interval < 1:
        parser.error("--interval must be at least one second")
    if not 1 <= args.port <= 65535:
        parser.error("--port must be in 1..65535")
    return args


def main(argv=None):
    args = arguments(argv)
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    if args.include_command:
        logger.warning("Full command lines enabled. Output may contain secrets.")
    if args.demo:
        logger.warning("Demo mode uses synthetic process data.")
    nvidia = Nvidia(args.interval)

    def sample():
        if args.demo:
            return demo(args.include_command)
        return poll(nvidia, args.proc, args.passwd, args.docker_socket, args.include_command)

    try:
        initial = sample()
        if args.once:
            print(json.dumps(asdict(initial), ensure_ascii=False))
            return int(any(initial.errors.values()))

        collector = Collector(initial, args.include_command, args.demo)
        registry = CollectorRegistry()
        registry.register(collector)
        stop = threading.Event()
        for sig in (signal.SIGTERM, signal.SIGINT):
            signal.signal(sig, lambda *_: stop.set())
        server, thread = start_http_server(args.port, addr=args.listen, registry=registry)
        logger.info("Serving /metrics on %s:%d", args.listen, args.port)
        failed = set()
        try:
            while True:
                for source, errors in collector.snapshot.errors.items():
                    if errors and source not in failed:
                        logger.warning("%s: %s", source, errors[0])
                        failed.add(source)
                    elif not errors and source in failed:
                        logger.info("%s recovered", source)
                        failed.remove(source)
                if stop.wait(args.interval):
                    break
                collector.snapshot = sample()
        finally:
            server.shutdown()
            server.server_close()
            thread.join()
    finally:
        nvidia.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
