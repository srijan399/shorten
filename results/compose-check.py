import json
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path
from urllib.parse import urlsplit

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

address = subprocess.check_output(
    ["docker", "compose", "port", "app", "8090"], text=True
).strip()
base = "http://" + address
for attempt in range(30):
    try:
        with urllib.request.urlopen(base + "/", timeout=1) as response:
            assert response.status == 200
        break
    except (urllib.error.URLError, TimeoutError):
        time.sleep(0.5)
else:
    raise SystemExit("App did not become ready")

request = urllib.request.Request(
    base + "/shorten",
    data=json.dumps({"long_url": "https://example.com/compose-check"}).encode(),
    headers={"Content-Type": "application/json"},
)
with urllib.request.urlopen(request, timeout=5) as response:
    print("Create/reuse status:", response.status)
    assert response.status in (200, 201)
    short_url = json.load(response)["short_url"]
with urllib.request.urlopen(request, timeout=5) as response:
    assert response.status == 200
    assert json.load(response)["short_url"] == short_url
    print("Duplicate reuse: OK")

code = urlsplit(short_url).path
opener = urllib.request.build_opener(NoRedirect)
for attempt in range(2):
    try:
        opener.open(base + code, timeout=5)
        raise AssertionError("Expected redirect")
    except urllib.error.HTTPError as response:
        assert response.code == 302, response.code
        assert response.headers["Location"] == "https://example.com/compose-check"
        print("Redirect:", response.code)
try:
    opener.open(base + "/unknown-compose-check-xyz", timeout=5)
    raise AssertionError("Expected 404")
except urllib.error.HTTPError as response:
    assert response.code == 404, response.code
    print("Unknown code:", response.code)
Path("results/compose-short-url.txt").write_text(short_url)
print("Public short URL:", short_url)
