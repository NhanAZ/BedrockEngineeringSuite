# AUDIT-0383 - Isolated BDS instances

- Commit subject: `feat(server): create isolated BDS test instances`
- Change type: local instance creation

Each instance receives a fresh extraction of the verified installation
archive, its own configuration, world directory, logs and UDP port numbers.
The instance record retains the BDS build and archive digest. Existing
directories are never overwritten. Ports are released after creation and
must be checked again at startup.

Synthetic tests cover distinct ports, configuration isolation, duplicate
names and settings, tampered archives, cancellation and cleanup. The opt-in
test also downloaded official Windows stable 1.26.71.1 and created an
isolated instance. Server startup and client connections remain untested here.
