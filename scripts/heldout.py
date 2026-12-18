"""Pre-registered, resumable ten-block Compose trial. No model credentials required."""

import functools
import json
import random
import time

import lab

OUT = lab.WORK / "repeat" / "heldout"


def plan():
    rng = random.Random(20261217)
    for i in range(10):
        order = list(lab.FAULTS)
        rng.shuffle(order)
        for j, scenario in enumerate(order):
            yield (
                f"OO-{8 * i + j + 1:03d}",
                scenario,
                rng.choice([4, 8]),
                rng.randint(7, 10),
                [45, 55, 70, 80, 95, 105, 115, 125, 135, 145][i],
            )


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    lab.guard()
    lab.port = functools.cache(lab.port)
    lab.container = functools.cache(lab.container)
    for tid, scenario, size, secs, delay in plan():
        path = OUT / (tid + ".json")
        if path.exists():
            existing = json.loads(path.read_text())
            if existing["scenario"] != scenario:
                raise RuntimeError("plan changed")
            if existing["mismatch"] >= 0:
                continue
            raise RuntimeError("Review interrupted run before resuming: " + tid)
        print(time.strftime("%H:%M:%S"), tid, scenario, flush=True)
        for attempt in range(3):
            try:
                lab.trial(
                    scenario, secs, batch=size, delay=delay, output=OUT, trial_id=tid
                )
                break
            except RuntimeError as exc:
                if str(exc) == "incomplete recovery":
                    print(tid, "failed verification retained", flush=True)
                    break
                if str(exc) != "unhealthy preflight" or attempt == 2:
                    raise
                time.sleep(4)


if __name__ == "__main__":
    main()
