"""Run a prepared disposable Endstone server without changing Windows exemptions."""

import sys

from endstone.cli.windows import WindowsBootstrap


class LocalBootstrap(WindowsBootstrap):
    def _add_loopback_exemption(self):
        pass


if __name__ == "__main__":
    bootstrap = LocalBootstrap(sys.argv[1], False, "", False)
    bootstrap._validate()
    bootstrap._prepare()
    sys.exit(bootstrap._run())
