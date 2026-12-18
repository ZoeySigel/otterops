"""Pin supplementary observability evidence to the same point-in-time cutoff as RCA."""

import json
import re
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def get(port, path, **kwargs):
    url = f"http://127.0.0.1:{port}/" + path + "?" + urllib.parse.urlencode(kwargs)
    with urllib.request.urlopen(url, timeout=7) as r:
        return json.load(r)


def main():
    runs = get(8790, "api/v1/incidents")["cases"]
    for r in runs:
        if r["origin"] != "Compose" or r["mismatch"] < 0:
            continue
        start = r["start"] / 1000
        end = start + r["Analysis"]["Cutoff"]
        ev = {}
        try:
            rows = get(19090, "api/v1/query", query='up{job="owlet"}', time=end)[
                "data"
            ]["result"]
            if rows:
                ev["query_prometheus"] = {
                    row["metric"]["instance"]: int(row["value"][1]) for row in rows
                }
            streams = get(
                13100,
                "loki/api/v1/query_range",
                query='{service_name="owlet"}',
                start=int(start * 1e9),
                end=int(end * 1e9),
                limit=100,
            )["data"]["result"]
            logs = {}
            for stream in streams:
                for _, line, *args in stream["values"]:
                    record = json.loads(line)
                    stage = record.get("msg")
                    if (
                        stage in ("worker.apply", "outbox.accept", "publisher.relay")
                        and float(record["time"][:4]) > 2000
                    ):
                        import datetime as dt

                        event_time = dt.datetime.fromisoformat(
                            record["time"]
                        ).timestamp()
                        if start <= event_time <= end:
                            logs[stage] = logs.get(stage, 0) + 1
            if logs:
                ev["search_logs"] = logs
            traces = get(
                13200, "api/search", start=int(start), end=int(end) + 1, limit=30
            )["traces"]
            for trace in traces:
                tid = trace["traceID"]
                if not re.fullmatch("[a-f0-9]{1,32}", tid):
                    continue
                if not start < int(trace["startTimeUnixNano"]) / 1e9 < end:
                    continue
                data = get(13200, "api/traces/" + tid)
                spans = [
                    span
                    for group in data.get("batches", [])
                    for scope in group.get("scopeSpans", [])
                    for span in scope.get("spans", [])
                    if start <= int(span["startTimeUnixNano"]) / 1e9
                    and int(span["endTimeUnixNano"]) / 1e9 <= end
                ]
                stages = {
                    s["name"]: round(
                        (int(s["endTimeUnixNano"]) - int(s["startTimeUnixNano"])) / 1e6,
                        2,
                    )
                    for s in spans
                    if s["name"]
                    in (
                        "worker.apply",
                        "outbox.accept",
                        "publisher.relay",
                        "/api/v1/videos/:id/favorite",
                    )
                }
                if stages:
                    ev["get_trace"] = {"trace_id": tid, "duration_ms": stages}
                    break
        except (OSError, ValueError, KeyError, TypeError) as e:
            print("partial", type(e).__name__, str(e)[:80])
        print(r["id"], list(ev))
        if ev:
            f = ROOT / "experiments/evidence"
            f.mkdir(exist_ok=True)
            (f / (r["id"] + ".json")).write_text(
                json.dumps({"cutoff": r["Analysis"]["Cutoff"], "tools": ev}, indent=2),
                encoding="utf8",
            )


if __name__ == "__main__":
    main()
