"""Check the synthetic TestMCWorldIndependentReader archive with Amulet.

Requires Python 3.12, amulet-leveldb 1.0.7 and amulet-nbt 2.1.8.
The database library can modify its directory, so it only opens a temporary copy.
"""

import json
from pathlib import Path, PurePosixPath
import struct
import sys
import tempfile
import warnings
import zipfile

import amulet_nbt
from leveldb import LevelDB


def read_tag(data):
    # The pinned Amulet API reports the number of bytes consumed for concatenated
    # little-endian disk NBT compounds.
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", FutureWarning)
        tag, consumed = amulet_nbt.load(
            data, compressed=False, little_endian=True, offset=True
        )
    assert consumed > 0
    return tag.compound, consumed


def check_section(data):
    assert data[:3] == bytes((9, 2, 0)), "section header"
    pos = 3
    for expected in ("minecraft:stone", "minecraft:water"):
        header = data[pos]
        pos += 1
        assert header == 2, "one-bit disk palette"
        words = struct.unpack_from("<128I", data, pos)
        pos += 512
        count = struct.unpack_from("<I", data, pos)[0]
        pos += 4
        assert count == 2, "palette count"
        names = []
        for _ in range(count):
            tag, size = read_tag(data[pos:])
            pos += size
            names.append(tag["name"].py_data)
            assert "states" in tag and "version" in tag, "block state NBT"
        assert names == ["minecraft:air", expected], names
        # Bedrock's index order is X, Z, Y, with 32 one-bit cells per word.
        cell = (8 << 8) | (8 << 4) | 5
        for index in range(4096):
            actual = (words[index // 32] >> (index % 32)) & 1
            assert actual == int(index == cell), (index, actual)
    assert pos == len(data), "trailing section bytes"


def verify(archive):
    with zipfile.ZipFile(archive) as z, tempfile.TemporaryDirectory() as temp:
        entries = z.infolist()
        names = [entry.filename for entry in entries]
        assert len(set(names)) == len(names), "duplicate ZIP entries"
        assert sum(entry.file_size for entry in entries) < 16 * 1024 * 1024
        root = Path(temp)
        (root / "db").mkdir()
        for entry in entries:
            path = PurePosixPath(entry.filename)
            assert not path.is_absolute() and ".." not in path.parts
            assert "\\" not in entry.filename and not entry.is_dir()
            if len(path.parts) == 2 and path.parts[0] == "db":
                (root / "db" / path.name).write_bytes(z.read(entry))
            else:
                assert entry.filename in (
                    "level.dat", "levelname.txt", "bedrock-engineering-suite.json"
                ), entry.filename
        level = z.read("level.dat")
        version, size = struct.unpack_from("<II", level)
        assert version == 10 and size == len(level) - 8
        meta, consumed = read_tag(level[8:])
        assert consumed == size
        assert meta["LevelName"].py_data == z.read("levelname.txt").decode()
        assert [meta[f"Spawn{axis}"].py_data for axis in "XYZ"] == [-8, 6, 8]
        assert meta["NetworkVersion"].py_data == 2259
        assert meta["StorageVersion"].py_data == 9
        report = json.loads(z.read("bedrock-engineering-suite.json"))
        assert report["columns"] == 3 and report["hashed"] is True
        assert report["sources"][0]["capture_id"] == "synthetic-fixture"
        assert report["sources"][0]["first_sequence"] == 1
        assert report["sources"][0]["last_sequence"] == 1
        assert len(report["sources"]) == 1 and report["palette_sha256"]
        db = LevelDB(str(root / "db"), create_if_missing=False)
        try:
            for dimension in range(3):
                key = struct.pack("<ii", -1, 0)
                if dimension:
                    key += struct.pack("<i", dimension)
                assert db.get(key + b",") == bytes((42,)), "chunk version"
                check_section(db.get(key + b"/\x00"))
        finally:
            db.close()
    return {"dimensions": 3, "layers_per_section": 2, "sources": 1, "status": "pass"}


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: verify-world-fixture.py synthetic.mcworld")
    print(json.dumps(verify(sys.argv[1]), sort_keys=True))
