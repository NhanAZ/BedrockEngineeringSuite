"""Local Golem adapter for the pinned Endstone release."""

import csv
import ctypes
import datetime
import json
import math
import os
from pathlib import Path
import re
import subprocess
import time
import uuid

import endstone
from endstone.event import (
    PlayerChatEvent, PlayerJoinEvent, PlayerQuitEvent, PlayerTeleportEvent, event_handler,
)
from endstone.level import Location
from endstone.plugin import Plugin

SCHEMA = "bedrockdebugproxy.golem.v1"
ADAPTER = "bedrockdebugproxy.golem.v2"
LIMIT = 1 << 20
UUID_FILE = re.compile(r"[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}")
PLAYER = ("state", "position", "isOnline", "isAlive", "teleport", "health")
SESSION = ("capabilities", "list", "subscribe", "events")
EVENTS = (PlayerJoinEvent, PlayerQuitEvent, PlayerChatEvent, PlayerTeleportEvent)


class Failure(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


def private_directory(path):
    """Create an owner-only mailbox directory and reject reparse points."""
    path.mkdir(parents=True, exist_ok=True)
    info = path.lstat()
    if path.is_symlink() or getattr(info, "st_file_attributes", 0) & 0x400:
        raise OSError("Mailbox directory is a link or reparse point")
    if os.name != "nt":
        path.chmod(0o700)
        return
    system = Path(os.environ["SystemRoot"]) / "System32"
    flags = subprocess.CREATE_NO_WINDOW
    sid_info = subprocess.run(
        [str(system / "whoami.exe"), "/user", "/fo", "csv", "/nh"],
        check=True, capture_output=True, text=True, creationflags=flags,
    )
    sid = next(csv.reader(sid_info.stdout.splitlines()))[1]
    if not re.fullmatch(r"S-\d+(?:-\d+)+", sid):
        raise OSError("Cannot identify mailbox owner")
    for options in (("/reset",), ("/inheritance:r", "/grant:r", f"*{sid}:(OI)(CI)F")):
        subprocess.run(
            [str(system / "icacls.exe"), str(path), *options],
            check=True, capture_output=True, creationflags=flags,
        )


def write_json(path, value):
    data = json.dumps(value, separators=(",", ":"), ensure_ascii=False, allow_nan=False).encode("utf-8")
    if len(data) > LIMIT:
        raise OSError("Mailbox message exceeds 1 MiB")
    temporary = path.with_name(path.name + "." + str(uuid.uuid4()) + ".tmp")
    with temporary.open("xb") as stream:
        stream.write(data)
    os.replace(temporary, path)


def mailbox_path(folder):
    path = (Path(folder).resolve() / "mailbox")
    if os.name == "nt":
        # The host executable may not opt in to Win32 long paths.
        slash = chr(92)
        prefix = slash * 2 + "?" + slash
        text = str(path)
        if not text.startswith(prefix):
            text = prefix + ("UNC" + slash + text[2:] if text.startswith(slash * 2) else text)
        path = Path(text)
    return path


class GolemAgent(Plugin):
    api_version = "0.11"
    version = "0.1.0"
    description = "Private local Golem adapter for Endstone"

    def on_enable(self):
        self.root = mailbox_path(self.data_folder)
        self.task = None
        self.active = False
        if endstone.__version__ != "0.11.18" or self.server.protocol_version != 2259:
            self.logger.error("Unsupported Endstone or Bedrock protocol version")
            self.close()
            return
        try:
            for directory in (self.root, self.root / "requests", self.root / "responses"):
                private_directory(directory)
            self.boot = str(uuid.uuid4())
            self.started = time.monotonic_ns()
            self.sequence = self.tick = 0
            self.event_sequence = 0
            self.subscriptions = set()
            self.events = []
            self.journal = self.root / f"journal-{self.boot}.jsonl"
            self.register_events(self)
            self.record("ready", {
                "source_reference": "7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b",
                "distribution_version": endstone.__version__,
                "revision_basis": "release version guard and matching source tree",
            })
            write_json(self.root / "ready.json", {
                "schema": SCHEMA, "boot": self.boot, "runtime": "endstone-local/0.1.0",
                "adapter": {
                    "schema": ADAPTER, "id": "endstone", "version": self.version,
                    "server": {"name": "Endstone", "version": self.server.version},
                    "capabilities": {"player_actions": PLAYER, "session_actions": SESSION, "events": True},
                },
            })
            self.active = True
            self.task = self.server.scheduler.run_task(self, self.pump, delay=1, period=1)
        except Exception as error:
            self.logger.error(f"Golem initialization failed: {error}")
            self.close()

    def on_disable(self):
        self.close()

    def close(self):
        self.active = False
        if getattr(self, "task", None) is not None:
            self.task.cancel()
        if hasattr(self, "root"):
            (self.root / "ready.json").unlink(missing_ok=True)

    def record(self, kind, data):
        row = {
            "schema": SCHEMA, "adapter_schema": ADAPTER, "adapter_id": "endstone",
            "boot": self.boot, "sequence": self.sequence + 1,
            "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
            "elapsed_nano": str(time.monotonic_ns() - self.started), "tick": self.tick,
            "kind": kind, "data": data,
        }
        encoded = (json.dumps(row, separators=(",", ":"), ensure_ascii=False, allow_nan=False) + "\n").encode()
        if self.journal.exists() and self.journal.stat().st_size + len(encoded) > 64 * LIMIT:
            raise OSError("Golem journal reached its 64 MiB limit")
        with self.journal.open("ab") as stream:
            stream.write(encoded)
        self.sequence += 1

    @event_handler
    def on_join(self, event: PlayerJoinEvent):
        self.observe(event)

    @event_handler
    def on_quit(self, event: PlayerQuitEvent):
        self.observe(event)

    @event_handler
    def on_chat(self, event: PlayerChatEvent):
        self.observe(event)

    @event_handler
    def on_teleport(self, event: PlayerTeleportEvent):
        self.observe(event)

    def observe(self, event):
        cls = type(event)
        if not self.active or cls not in self.subscriptions:
            return
        self.event_sequence += 1
        row = {
            "sequence": self.event_sequence, "class": cls.__name__, "tick": self.tick,
            "player": event.player.name, "cancelled": getattr(event, "is_cancelled", False),
        }
        self.events.append(row)
        if len(self.events) > 4096:
            del self.events[0]
        try:
            self.record("event", row)
        except OSError as error:
            self.logger.error(f"Golem journal failed: {error}")
            self.close()

    def pump(self):
        if not self.active:
            return
        self.tick += 1
        try:
            requests = self.root / "requests"
            candidates = sorted(p for p in requests.iterdir() if p.name.endswith(".json"))
            if not candidates:
                return
            request = candidates[0]
            transport = request.name[:-5]
            claimed = request.with_name(request.name + ".claimed")
            response_path = self.root / "responses" / (transport + ".json")
            if claimed.exists() or response_path.exists():
                request.rename(request.with_name(request.name + "." + str(uuid.uuid4()) + ".duplicate"))
                self.record("request.rejected", {"reason": "duplicate", "id": transport})
                return
            request.rename(claimed)
            info = claimed.lstat()
            if (not UUID_FILE.fullmatch(transport) or claimed.is_symlink() or
                    getattr(info, "st_file_attributes", 0) & 0x400 or not claimed.is_file() or info.st_size > LIMIT):
                self.record("request.rejected", {"reason": "invalid_file", "id": transport})
                return
            try:
                def reject_constant(value):
                    raise ValueError(f"Invalid JSON constant {value}")

                envelope = json.loads(claimed.read_text(encoding="utf-8"), parse_constant=reject_constant)
                action = envelope["request"]
                if (envelope.get("transport_id") != transport or not isinstance(action, dict) or
                        not isinstance(action.get("id"), str) or not 0 < len(action["id"]) <= 32768 or
                        not isinstance(action.get("op"), str) or not 0 < len(action["op"]) <= 32768):
                    raise ValueError("Invalid request")
            except (ValueError, TypeError, KeyError, AttributeError, RecursionError):
                self.record("request.rejected", {"reason": "invalid_request", "id": transport})
                return
            response = {
                "schema": ADAPTER, "adapter_id": "endstone", "boot": self.boot,
                "transport_id": transport, "id": action["id"], "tick": self.tick,
            }
            self.record("request", envelope)
            try:
                if (envelope.get("schema") != ADAPTER or envelope.get("adapter_id") != "endstone" or
                        envelope.get("boot") != self.boot):
                    raise Failure("identity_mismatch", "Request belongs to another boot or adapter")
                deadline = envelope.get("deadline_unix_ms", 0)
                now = time.time_ns() // 1_000_000
                if type(deadline) is not int or deadline <= now:
                    raise Failure("deadline_exceeded", "Request deadline expired")
                if deadline > now + 600_000:
                    raise ValueError("Deadline exceeds ten minutes")
                if (requests / (transport + ".cancel")).exists():
                    raise Failure("cancelled", "Request cancelled")
                response.update(ok=True, result=self.execute(action))
            except (Failure, ValueError, TypeError, KeyError) as error:
                code = error.code if isinstance(error, Failure) else "invalid_argument"
                response.update(ok=False, error=str(error), failure={"code": code, "message": str(error)})
            except Exception as error:
                response.update(ok=False, error=str(error), failure={"code": "internal_error", "message": str(error)})
            self.record("response", response)
            write_json(response_path, response)
        except OSError as error:
            self.logger.error(f"Golem mailbox failed: {error}")
            self.close()

    def execute(self, action):
        op = action["op"]
        args = action.get("args", {})
        allowed = {
            "capabilities": (), "list": (), "subscribe": ("class",), "events": ("after",),
            "state": (), "position": (), "isOnline": (), "isAlive": (),
            "teleport": ("x", "y", "z"), "health": ("value",),
        }
        if op not in allowed:
            raise Failure("unsupported_action", "Unsupported adapter action")
        if not isinstance(args, dict) or set(args) - set(allowed[op]):
            raise ValueError("Invalid arguments")
        if op == "capabilities":
            return {"evidence": "server_side_observation", "player_actions": PLAYER, "session_actions": SESSION,
                    "limitations": ["Existing online players only", "No simulated login or player creation"]}
        if op == "list":
            return [player.name for player in self.server.online_players]
        if op == "subscribe":
            name = args.get("class")
            cls = next((cls for cls in EVENTS if cls.__name__ == name), None)
            if cls is None:
                raise ValueError("Unsupported event class")
            self.subscriptions.add(cls)
            return {"class": name, "after": self.event_sequence}
        if op == "events":
            after = args.get("after", 0)
            if type(after) is not int or after < 0 or (self.events and after < self.events[0]["sequence"] - 1):
                raise ValueError("Event cursor expired or invalid")
            return {"next": self.event_sequence, "events": [e for e in self.events if e["sequence"] > after]}
        name = action.get("player")
        player = next((p for p in self.server.online_players if p.name == name), None)
        if player is None or not player.is_valid:
            raise ValueError("Unknown online player")
        location = player.location
        position = {"x": location.x, "y": location.y, "z": location.z}
        if op == "state":
            return {"name": player.name, "online": True, "alive": not player.is_dead,
                    "position": position, "world": location.dimension.level.name, "health": player.health}
        if op == "position":
            return position
        if op == "isOnline":
            return True
        if op == "isAlive":
            return not player.is_dead
        if op == "teleport":
            coords = [args.get(key) for key in ("x", "y", "z")]
            if any(type(v) not in (float, int) or not math.isfinite(v) or abs(v) > 30_000_000 for v in coords):
                raise ValueError("Invalid coordinates")
            return {"success": player.teleport(Location(location.dimension, *coords, location.pitch, location.yaw))}
        if op == "health":
            if "value" in args:
                value = args["value"]
                if type(value) is not int or not 0 <= value <= player.max_health:
                    raise ValueError("Health outside player range")
                player.health = value
            return player.health
        raise Failure("unsupported_action", "Unsupported adapter action")
