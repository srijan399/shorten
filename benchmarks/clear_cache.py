import json
import subprocess
from pathlib import Path

dataset = Path(__file__).resolve().with_name("codes.json")
codes = json.loads(dataset.read_text())

if not codes:
    raise SystemExit("No benchmark codes found")

subprocess.run(
    [
        "docker", "compose", "exec", "-T",
        "redis", "redis-cli", "DEL", *codes
    ],
    check=True,
)

print(f"Cleared cache entries for {len(codes)} benchmark codes")
