"""Reduce Owlet HA output to public, point-in-time counters. No cookies or IDs."""

import bisect
import json
import sys
from pathlib import Path


def export(src, out):
    def read(file):
        return json.loads((src / file).read_text(encoding="utf-8-sig"))

    samples = [json.loads(row) for row in (src / "samples.jsonl").open(encoding="utf8")]
    times = [s["unix_ns"] for s in samples]
    checks = read("reconciliation.json")
    cases = {c["name"]: c for c in read("cases.json")}
    out.mkdir(parents=True, exist_ok=True)
    for index, (name, label) in enumerate(
        [
            ("worker-stop", "worker"),
            ("publisher-stop", "publisher"),
            ("api-stop-r1", "api"),
            ("baseline", "healthy"),
        ],
        1,
    ):
        start = read(name + "-started.json")["begin_unix_ns"]
        points = []
        for row in read(name + "-seconds.json"):
            second = row["second"] + 1
            cutoff = start + second * 10**9
            values = {
                "t": second,
                "qps": row["planned"],
                "success": round(row["success"] * 100 / row["planned"], 4),
                "p95": round(row["p95_ms"], 2),
            }
            for sample in samples[
                bisect.bisect_left(times, cutoff - 2 * 10**9) : bisect.bisect_right(
                    times, cutoff
                )
            ]:
                if "backends" in sample:
                    values["apis"] = sum(
                        v.startswith("UP") for v in sample["backends"].values()
                    )
                if "pending_outbox" in sample:
                    values["outbox"] = sample["pending_outbox"]
                for q in sample.get("queues", []):
                    if q["name"] == "owlet.core.action_changed":
                        values.update(
                            ready=q["messages_ready"],
                            consumers=q["consumers"],
                            unacked=q["messages_unacknowledged"],
                        )
            points.append(values)
        c = cases[name]
        events = c["events"]
        meta = {
            "id": f"HA-{index:03}",
            "origin": "Owlet HA",
            "start": start // 10**6,
            "truth": label,
            "onset": round((events[0]["started_unix_ns"] - start) / 1e9, 2)
            if events
            else 0,
            "repair": round((events[1]["started_unix_ns"] - start) / 1e9, 2)
            if len(events) > 1
            else 0,
            "verify": c.get("backlog_recovery_seconds", 0),
            "writes": c["write_success"],
            "mismatch": sum(
                checks[k]
                for k in (
                    "missing_accepted_intents",
                    "missing_consumer_receipts",
                    "counter_mismatches",
                )
            ),
            "points": points,
        }
        (out / (meta["id"] + ".json")).write_text(
            json.dumps(meta, separators=(",", ":")), encoding="utf8"
        )
        print(
            meta["id"],
            len(points),
            max(p.get("ready", 0) for p in points),
            max(p.get("outbox", 0) for p in points),
        )


if __name__ == "__main__":
    export(Path(sys.argv[1]), Path("experiments/fixtures"))
