"""Optional public read-only health probe. Does not follow redirects."""

import http.client
import json
import os
import time


def once():
    host = os.environ.get("OTTER_PROBE_HOST")
    if not host:
        raise SystemExit("Set OTTER_PROBE_HOST to the public hostname of your service")
    c = http.client.HTTPSConnection(host, timeout=4)
    t = time.monotonic()
    try:
        c.request("GET", "/livez", headers={"User-Agent": "OtterOps/0.1"})
        r = c.getresponse()
        ok = r.status == 200 and json.loads(r.read(1024)).get("status") == "ok"
    except (OSError, ValueError, http.client.HTTPException, AttributeError):
        ok = False
    finally:
        c.close()
    return {
        "at": time.time(),
        "live": ok,
        "ms": round((time.monotonic() - t) * 1000, 1),
    }


if __name__ == "__main__":
    while True:
        print(json.dumps(once()), flush=True)
        time.sleep(60)
