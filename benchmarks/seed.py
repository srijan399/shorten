import json
import os
import uuid
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

endpoint = os.environ.get(
    "SHORTEN_ENDPOINT",
    "http://localhost:8090/shorten",
)

run_id = uuid.uuid4().hex
codes = []

for i in range(1500):
    payload = json.dumps({
        "long_url": f"https://example.com/benchmark/{run_id}/{i}"
    }).encode()

    request = Request(
        endpoint,
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )

    try:
        with urlopen(request, timeout=10) as response:
            result = json.load(response)
    except HTTPError as error:
        detail = error.read().decode(errors="replace").strip()
        raise SystemExit(
            f"Seed failed at mapping {i + 1}: HTTP {error.code}: {detail}"
        ) from None

    code = urlsplit(result["short_url"]).path.rsplit("/", 1)[-1]
    codes.append(code)

Path(__file__).resolve().with_name("codes.json").write_text(json.dumps(codes))
print(f"Created {len(codes)} mappings")