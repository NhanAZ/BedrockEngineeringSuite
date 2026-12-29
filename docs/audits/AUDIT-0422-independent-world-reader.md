# AUDIT-0422 — Independent world reader

P2-C04 adds an opt-in test of the generated synthetic archive using Amulet's
Mojang LevelDB binding and NBT reader. The reader opens a temporary copy of the
database because opening it may modify database files. No Minecraft client,
private capture or external world is used.

The test checks the level header and metadata, chunk keys and versions in three
dimensions, both block layers, every palette reference, NBT state fields and
the serialized synthetic source report. The separate
[overlay test](AUDIT-0420-world-overlay-precedence.md) exercises provenance
from actual synthetic capture records.

The independent check passed on Windows with Python 3.12.10,
[amulet-leveldb 1.0.7](https://pypi.org/project/amulet-leveldb/1.0.7/),
[amulet-nbt 2.1.8](https://pypi.org/project/amulet-nbt/2.1.8/),
amulet-mutf8 1.0.7 and numpy 1.26.4. The installed Windows CPython 3.12
wheel hashes matched PyPI's release metadata.

| Wheel | SHA-256 |
| --- | --- |
| amulet-leveldb | `3dd3ff2097808e69c973c701f33c6d9f520b310ee58c17de82ecc26122c9faca` |
| amulet-nbt | `72b8db889eb94cf9955681174c4501ff4c40c785a9e7e6555924fd2fe92d6efa` |
| amulet-mutf8 | `ac0d9c19408bf9803de9ad402c53f9b4192d4a19c8d4053ca23239162998f5f5` |
| numpy | `08beddf13648eb95f8d867350f6a018a4be2e5ad54c8d8caed89ebca558b2818` |

The reader projects are [Amulet-LevelDB](https://github.com/Amulet-Team/Amulet-LevelDB)
and [Amulet-NBT](https://github.com/Amulet-Team/Amulet-NBT). They are optional
test tools and are not linked into the product. This check does not establish
that a retail client can import the archive.

To repeat the check, install the two pinned Amulet packages in a Python 3.12
environment, set `BES_WORLD_READER_PYTHON` to that environment's Python
executable, and run the following command from the repository root.

```powershell
go test ./internal/bedrock -run '^TestMCWorldIndependentReader$' -count=1 -v
```

The test skips when the variable is unset. A successful run prints the
independent reader's result. The project-wide quality gate remains applicable.
