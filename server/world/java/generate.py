"""Regenerate the pinned Java block conversion data used by this package."""
import gzip
import json
from pathlib import Path
from urllib.request import urlopen

COMMIT = "abfaadb4c45e2968a98fc927d32f7c648962d8ad"
BASE = f"https://raw.githubusercontent.com/PrismarineJS/minecraft-data/{COMMIT}/data/"


def read(path):
    """Read one JSON file at the pinned minecraft-data revision."""
    with urlopen(BASE + path, timeout=60) as response:
        return json.load(response)


def canonical(value):
    """Sort property keys so equivalent state strings share one lookup key."""
    name, _, properties = value.partition("[")
    pairs = sorted(filter(None, properties.removesuffix("]").split(",")))
    return name + "[" + ",".join(pairs) + "]"


states = {canonical(key): value for key, value in read("bedrock/1.26.30/blocksJ2B.json").items()}
defaults = {}
for block in read("pc/1.21.11/blocks.json"):
    index = block["defaultState"] - block["minStateId"]
    properties = {}
    for prop in reversed(block["states"]):
        value = index % prop["num_values"]
        index //= prop["num_values"]
        if "values" in prop:
            value = prop["values"][value]
        elif prop["type"] == "bool":
            value = "true" if value == 0 else "false"
        properties[prop["name"]] = str(value)
    defaults["minecraft:" + block["name"]] = properties

# legacy.json only lists the metadata a pre-flattening world saved for each state.
# Schematic tools also wrote other values, and old Java read them through each
# block's getStateFromMeta (checked against the 1.8.9 source): blocks facing a
# horizontal side used EnumFacing.getFront (meta % 6) and turned up or down into
# north, torches stood up unless the value named a wall (1-4), and portals ran
# along X unless (meta & 3) == 2.
def front_facing(meta):
    meta %= 6
    return meta if meta >= 2 else 2


def torch(meta):
    return meta if 1 <= meta <= 4 else 5


def portal(meta):
    return 2 if meta & 3 == 2 else 1


OLD_JAVA_METADATA = {
    50: torch,  # torch
    54: front_facing,  # chest
    61: front_facing,  # furnace
    62: front_facing,  # lit_furnace
    65: front_facing,  # ladder
    68: front_facing,  # wall_sign
    75: torch,  # unlit_redstone_torch
    76: torch,  # redstone_torch
    90: portal,  # portal
    130: front_facing,  # ender_chest
    146: front_facing,  # trapped_chest
    177: front_facing,  # wall_banner
}
legacy = read("pc/common/legacy.json")["blocks"]
for block, rule in OLD_JAVA_METADATA.items():
    for meta in range(16):
        legacy.setdefault(f"{block}:{meta}", legacy[f"{block}:{rule(meta)}"])
missing = sorted({key.partition(":")[0] for key in legacy} - {key.partition(":")[0] for key in legacy if key.endswith(":0")}, key=int)
if missing:
    raise SystemExit(f"legacy IDs without metadata 0 need a getStateFromMeta rule: {missing}")
mapping = {"states": states, "defaults": defaults, "legacy": legacy}
data = json.dumps(mapping, sort_keys=True, separators=(",", ":")).encode()
Path(__file__).with_name("mapping.json.gz").write_bytes(gzip.compress(data, mtime=0))
