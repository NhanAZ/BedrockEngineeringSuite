# AUDIT-0460 — Historical profile installation verification

## Results

At suite revision `dc97c31842632ee50e215e14efe1a639f5ccab3a`, the
historical builder produced Windows amd64 runtimes for 1.26.60, 1.26.61,
1.26.62 and 1.26.66. Each legacy profile and network-settings test passed.
The builds reported protocol 2225.

An ephemeral Ed25519 test key signed the four manifests. The catalog
verifier accepted them, and a host built with the matching public key
selected each runtime from an isolated application-data directory. The
default 1.26.71 profile remained available. Altering the isolated 1.26.62
binary caused the host to reject it with a size or SHA-256 mismatch.

This verifies local build, signing and selection. No production key was
established, no artifacts were published, and no live Bedrock login,
pack exchange or spawn was tested. The 2193 group remains unimplemented.
See [the build audit](AUDIT-0459-historical-profiles.md) for the compile
failure and the proposed live validation.
