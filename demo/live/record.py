#!/usr/bin/env python3
"""Record a tape against real terraform. Usage: python demo/live/record.py <tfui> <tape> <frame-dir>

Macro mode never runs terraform, so a screen that shows terraform's own answer (Console, Outputs, Validate, ...)
records empty there. This drives tfui in a pseudo-terminal instead, on a throwaway copy of demo/live/acme-infra, which
needs no network. A tape uses the macro commands key, type (a string, key by key), sleep and wait view; a
"# args:" line holds extra tfui flags.
"""

import fcntl
import json
import os
import pty
import re
import select
import shutil
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time
from pathlib import Path

WIDTH, HEIGHT = 80, 20
MEMBER = "environments/production"
TIMEOUT = 15
KEYS = {
    "enter": "\r", "esc": "\x1b", "space": " ", "backspace": "\x7f", "tab": "\t",
    "up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D", "ctrl+u": "\x15", "ctrl+w": "\x17",
}
# Variables that make tfui run headless.
HEADLESS = ("CI", "CLAUDECODE", "AI_AGENT")
ESCAPES = re.compile(r"\x1b\[[0-9;]*m")


def seconds(duration: str) -> float:
    number, unit = re.fullmatch(r"([\d.]+)(ms|s)", duration).groups()
    return float(number) / (1000 if unit == "ms" else 1)


def prepare(root: Path, env: dict[str, str]) -> Path:
    project = root / "acme-infra"
    shutil.copytree(Path(__file__).parent / "acme-infra", project)
    targets = ["-target=terraform_data.api", "-target=terraform_data.database"]
    steps = [
        ["init"],
        ["apply", "-auto-approve", *targets],
        ["apply", "-auto-approve", "-refresh-only"],
        ["workspace", "new", "blue"],
        ["workspace", "new", "green"],
        ["workspace", "select", "default"],
    ]
    for step in steps:
        subprocess.run(["terraform", f"-chdir={project / MEMBER}", *step], env=env, check=True, capture_output=True)
    subprocess.run(
        ["terraform", f"-chdir={project / 'environments/staging'}", "init"], env=env, capture_output=True, check=False
    )
    return project


class Session:
    def __init__(self, command: list[str], env: dict[str, str], frames: Path) -> None:
        self.frames = frames
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            time.sleep(0.2)  # the parent sets the window size first
            os.execvpe(command[0], command, env)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", HEIGHT, WIDTH, 0, 0))

    def drain(self, duration: float) -> None:
        end = time.monotonic() + duration
        while (left := end - time.monotonic()) > 0:
            if select.select([self.fd], [], [], left)[0]:
                try:
                    data = os.read(self.fd, 65536)
                except OSError:
                    return
                # Bubble Tea asks a terminal for its cursor and background; answer, or it waits.
                if b"\x1b]11;?" in data:
                    os.write(self.fd, b"\x1b]11;rgb:0b0b/0606/0505\x1b\\")
                if b"\x1b[6n" in data:
                    os.write(self.fd, b"\x1b[1;1R")

    def view(self) -> str:
        files = sorted(self.frames.glob("frame_*.txt"))
        return ESCAPES.sub("", files[-1].read_text()) if files else ""

    def wait_view(self, text: str) -> None:
        end = time.monotonic() + TIMEOUT
        while text not in " ".join(self.view().split()):
            if time.monotonic() > end:
                sys.exit(f"ERROR: timed out waiting for {text!r}; the view is:\n{self.view()}")
            self.drain(0.05)

    def send(self, text: str) -> None:
        os.write(self.fd, text.encode())
        self.drain(0.08)


def play(session: Session, tape: Path) -> None:
    for line in tape.read_text().splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        command, _, argument = line.partition(" ")
        if command == "key":
            session.send(KEYS.get(argument, argument))
        elif command == "type":
            for char in argument:
                session.send(char)
        elif command == "sleep":
            session.drain(seconds(argument))
        elif command == "wait" and argument.startswith("view "):
            session.wait_view(argument.removeprefix("view "))
        else:
            sys.exit(f"ERROR: {tape.name}: unknown command {line!r}")


def write_manifest(frames: Path, ended: float) -> None:
    """tfui times an interactive recording between keys only, so take each frame's time from its file."""
    files = sorted(frames.glob("frame_*.txt"))
    times = [f.stat().st_mtime for f in files] + [ended]
    meta = [
        {"file": f.name, "delay_ms": round((times[i + 1] - times[i]) * 1000), "width": WIDTH, "height": HEIGHT}
        for i, f in enumerate(files)
    ]
    (frames / "manifest.json").write_text(json.dumps({"width": WIDTH, "height": HEIGHT, "frames": meta}))


def main() -> None:
    tfui, tape, frames = os.path.abspath(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3]).resolve()
    env = {k: v for k, v in os.environ.items() if k not in HEADLESS and not k.startswith(("TF_", "CLAUDE"))}
    env |= {"TERM": "xterm", "COLORTERM": "", "CLICOLOR_FORCE": "1"}
    args = re.search(r"^# args: (.*)$", tape.read_text(), re.M)
    # /tmp keeps the path short on the Context screen.
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="tfui-") as root:
        project = prepare(Path(root), env)
        command = [tfui, "--project", str(project), "--record", str(frames)]
        command += args.group(1).split() if args else ["--chdir", MEMBER]
        session = Session(command, env, frames)
        try:
            play(session, tape)
            ended = time.time()
        finally:
            os.kill(session.pid, signal.SIGKILL)
            os.waitpid(session.pid, 0)
        write_manifest(frames, ended)


if __name__ == "__main__":
    main()
