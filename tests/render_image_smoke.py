"""Read-only smoke checks for the disposable CI Render image on loopback."""
import json
import re
import time
import urllib.error
import urllib.request

BASE = "http://127.0.0.1:15174"


def get(path):
    try:
        with urllib.request.urlopen(BASE + path, timeout=3) as response:
            return response.status, response.read(), response.headers
    except urllib.error.HTTPError as error:
        return error.code, error.read(), error.headers


deadline = time.monotonic() + 240
while True:
    try:
        status, body, _ = get("/api/health")
        if status == 200 and json.loads(body).get("status") == "ok":
            break
    except (OSError, ValueError):
        pass
    if time.monotonic() >= deadline:
        raise SystemExit("Render image did not become healthy")
    time.sleep(1)

status, body, headers = get("/")
if status != 200 or b"<html" not in body.lower() or "text/html" not in headers.get("Content-Type", ""):
    raise SystemExit("Render image did not serve the website")
asset = re.search(rb'src="(/assets/[^"\s]+\.js)"', body)
if not asset:
    raise SystemExit("Render image homepage did not reference a local JavaScript asset")
status, asset_body, asset_headers = get(asset.group(1).decode("ascii"))
if status != 200 or not asset_body or "javascript" not in asset_headers.get("Content-Type", ""):
    raise SystemExit("Render image did not serve its JavaScript asset")
status, privacy, _ = get("/privacy")
if status != 200 or b"<html" not in privacy.lower():
    raise SystemExit("Render image did not serve the privacy page")
status, _, _ = get("/api/sessions")
if status != 401:
    raise SystemExit(f"Protected API route returned {status}, expected 401")
print("Render image served the website and API on the configured port")
