import json
import os
import subprocess
import time
import urllib.error
import urllib.request
from urllib.parse import urlsplit, urlunsplit

name = "shorten-image-check"
env = os.environ.copy()
parsed = urlsplit(env["DOCKER_POSTGRES_CONNECTION_URL"])
credentials = parsed.netloc.rsplit("@", 1)[0]
if "@" not in parsed.netloc:
    raise SystemExit("Expected a PostgreSQL URL with credentials")
env["DOCKER_POSTGRES_CONNECTION_URL"] = urlunsplit(parsed._replace(netloc=credentials + "@postgres:5432"))
env["REDIS_ADDR"] = "redis:6379"
env["BASE_URL"] = "http://localhost:18090"

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

started = False
try:
    subprocess.run([
        "docker", "run", "--rm", "-d", "--name", name,
        "--network", "shorten_default", "-p", "127.0.0.1:18090:8090",
        "-e", "DOCKER_POSTGRES_CONNECTION_URL", "-e", "REDIS_ADDR",
        "-e", "BASE_URL", "shorten:dev",
    ], env=env, check=True, stdout=subprocess.DEVNULL)
    started = True
    for attempt in range(30):
        try:
            with urllib.request.urlopen("http://localhost:18090/", timeout=1) as response:
                assert response.status == 200
            break
        except (urllib.error.URLError, TimeoutError):
            time.sleep(0.5)
    else:
        raise SystemExit("Container did not become ready")

    request = urllib.request.Request(
        "http://localhost:18090/shorten",
        data=json.dumps({"long_url": "https://example.com/docker-image-check"}).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(request, timeout=5) as response:
        print("Shorten status:", response.status)
        short_url = json.load(response)["short_url"]

    opener = urllib.request.build_opener(NoRedirect)
    for attempt in range(2):
        try:
            opener.open(short_url, timeout=5)
            raise AssertionError("Expected a redirect")
        except urllib.error.HTTPError as response:
            assert response.code == 302, response.code
            assert response.headers["Location"] == "https://example.com/docker-image-check"
            print("Redirect status:", response.code)

    subprocess.run(["docker", "exec", name, "id"], check=True)
    subprocess.run(["docker", "logs", name], check=True)
finally:
    if started:
        subprocess.run(["docker", "stop", "-t", "2", name], stdout=subprocess.DEVNULL)
