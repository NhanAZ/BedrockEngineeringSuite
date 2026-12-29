# AUDIT-0382 - BDS build installation

- Commit subject: `feat(server): install selected BDS build`
- Change type: local download and installation

The installer stages one official archive and publishes it with the extracted
server and a SHA-256 receipt after validation. It rejects unsafe paths,
links, conflicting entries and excessive sizes. It leaves existing builds
untouched. Range requests check response boundaries and the entity tag when
available. Source checksums are checked when supplied.

Synthetic tests cover successful installation, malformed archives, download
errors, checksum failures, changing entity tags and cleanup. An opt-in live
test downloaded official Windows stable 1.26.71.1 and extracted it
successfully. The locally computed SHA-256 was
`eb4e3845b3d4bb31b4bbb520fa0c102e4106e2f94df3dd9b17dc57273d2d29ed`.
The official links response supplied no archive checksum. The executable
was not run in this test. Linux installation and server startup remain
unverified by this live check.
