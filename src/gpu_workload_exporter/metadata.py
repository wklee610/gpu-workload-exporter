"""Resolve a GPU PID using host procfs and a single Docker list per poll."""

import http.client
import json
import re
import shlex
import socket
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Container:
    name: str
    image: str
    image_id: str


class _UnixConnection(http.client.HTTPConnection):
    def __init__(self, path: str):
        super().__init__("localhost", timeout=2)
        self.path = path

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.path)


def docker_containers(path: str) -> dict[str, Container]:
    connection = _UnixConnection(path)
    try:
        connection.request("GET", "/containers/json")
        with connection.getresponse() as response:
            if response.status != 200:
                raise OSError(f"Docker HTTP {response.status}")
            rows = json.load(response)
        return {
            row["Id"]: Container(
                (row.get("Names") or [""])[0].lstrip("/"), row["Image"], row.get("ImageID", "")
            )
            for row in rows
        }
    finally:
        connection.close()


# Only Docker cgroup layouts. An arbitrary 64-character path is not a container.
_DOCKER = re.compile(r"(?:/docker/|/docker-)([a-f0-9]{64})(?:\.scope)?(?:/|$)", re.MULTILINE)


def docker_id(cgroups: str) -> str:
    match = _DOCKER.search(cgroups)
    return match[1] if match else ""


@dataclass(frozen=True)
class Identity:
    uid: str = ""
    username: str = ""
    process: str = ""
    container_id: str = ""
    start_ticks: int | None = None
    command: str = ""


def passwd_names(path: Path) -> dict[str, str]:
    names = {}
    for line in path.read_text(errors="replace").splitlines():
        fields = line.split(":")
        if len(fields) >= 3 and fields[2].isdecimal():
            names.setdefault(fields[2], fields[0])
    return names


def _start_ticks(directory: Path) -> int:
    # comm (field 2) can contain spaces and closing parentheses.
    fields = (directory / "stat").read_text(errors="replace").rsplit(")", 1)[1].split()
    return int(fields[19])


def read_identity(
    root: Path, pid: int, users: dict[str, str], command: bool
) -> tuple[Identity, bool]:
    """Preserve partial attribution on restricted /proc. Discard a reused PID."""
    directory = root / str(pid)
    complete = True

    def read(name: str) -> bytes:
        nonlocal complete
        try:
            return (directory / name).read_bytes()
        except OSError:
            complete = False
            return b""

    try:
        start = _start_ticks(directory)
        status = read("status")
        uid_match = re.search(rb"^Uid:\s*\d+\s+(\d+)", status, re.MULTILINE)
        uid = uid_match[1].decode() if uid_match else ""
        name = read("comm").decode(errors="replace").removesuffix("\n")
        cid = docker_id(read("cgroup").decode(errors="replace"))
        cmd = ""
        if command:
            raw = read("cmdline").removesuffix(b"\0")
            if raw:
                cmd = shlex.join(arg.decode(errors="replace") for arg in raw.split(b"\0"))
            else:
                complete = False
        if _start_ticks(directory) != start:
            return Identity(), False
    except (OSError, ValueError, IndexError):
        return Identity(), False

    return Identity(uid, users.get(uid, uid), name, cid, start, cmd), bool(
        uid and name and complete
    )
