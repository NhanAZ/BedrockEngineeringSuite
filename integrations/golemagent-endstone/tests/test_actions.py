import unittest
from types import SimpleNamespace
from unittest.mock import patch

import endstone_golem_agent as adapter


class Player:
    def __init__(self):
        self.name = "ContractTest"
        self.is_valid = True
        self.is_dead = False
        self.health = 20
        self.max_health = 20
        dimension = SimpleNamespace(level=SimpleNamespace(name="world"))
        self.location = SimpleNamespace(dimension=dimension, x=1, y=2, z=3, pitch=0, yaw=0)

    def teleport(self, location):
        self.location = location
        return True


class Location:
    def __init__(self, dimension, x, y, z, pitch, yaw):
        self.dimension, self.x, self.y, self.z = dimension, x, y, z
        self.pitch, self.yaw = pitch, yaw


class Join:
    def __init__(self, player):
        self.player = player


class Teleport(Join):
    is_cancelled = False


class Harness:
    execute = adapter.GolemAgent.execute
    observe = adapter.GolemAgent.observe

    def __init__(self, player):
        self.server = SimpleNamespace(online_players=[player])
        self.active = True
        self.subscriptions = set()
        self.events = []
        self.event_sequence = self.tick = 0
        self.journal = []

    def record(self, kind, row):
        self.journal.append((kind, row))


class ActionsTest(unittest.TestCase):
    def test_player_actions_and_events(self):
        player = Player()
        host = Harness(player)
        with patch.object(adapter, "EVENTS", (Join, Teleport)), patch.object(adapter, "Location", Location):
            host.execute({"op": "subscribe", "args": {"class": "Join"}})
            host.execute({"op": "subscribe", "args": {"class": "Teleport"}})
            host.observe(Join(player))
            self.assertEqual(host.execute({"op": "list"}), ["ContractTest"])
            state = host.execute({"op": "state", "player": player.name})
            self.assertTrue(state["online"] and state["alive"])
            self.assertEqual(state["world"], "world")
            self.assertEqual(host.execute({"op": "health", "player": player.name, "args": {"value": 15}}), 15)
            self.assertTrue(host.execute({
                "op": "teleport", "player": player.name, "args": {"x": 10, "y": 80, "z": 10},
            })["success"])
            host.observe(Teleport(player))
            events = host.execute({"op": "events"})["events"]
            self.assertEqual([row["class"] for row in events], ["Join", "Teleport"])
            self.assertEqual([row["sequence"] for row in events], [1, 2])
            self.assertEqual(host.execute({"op": "position", "player": player.name})["y"], 80)
            self.assertEqual(len(host.journal), 2)

    def test_invalid_and_unsupported_actions(self):
        host = Harness(Player())
        with self.assertRaises(adapter.Failure) as failure:
            host.execute({"op": "spawn"})
        self.assertEqual(failure.exception.code, "unsupported_action")
        for request in (
            {"op": "state", "player": "missing"},
            {"op": "health", "player": "ContractTest", "args": {"value": 21}},
            {"op": "teleport", "player": "ContractTest", "args": {"x": float("nan"), "y": 0, "z": 0}},
            {"op": "list", "args": {"unexpected": True}},
        ):
            with self.assertRaises(ValueError):
                host.execute(request)


if __name__ == "__main__":
    unittest.main()
