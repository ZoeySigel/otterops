"""Local, allowlisted fault control and business probes for a disposable Compose stack."""

import base64
import csv
import json
import math
import os
import socket
import subprocess
import sys
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
WORK = ROOT / ".runtime"
sys.path.insert(0, str(WORK / "lib"))
import pymysql
import yaml

PROJECT = "otterops-sandbox"
FILE = WORK / "lab.yml"
FAULTS = [
    "api",
    "worker",
    "publisher",
    "redis",
    "mysql",
    "rabbitmq",
    "healthy",
    "burst",
]


def dc(*args):
    return subprocess.check_output(
        ["docker", "compose", "--project-name", PROJECT, "-f", str(FILE), *args],
        cwd=ROOT,
        text=True,
        encoding="utf8",
    )


def port(service, p):
    host, num = dc("port", service, str(p)).strip().split(":")
    if host != "127.0.0.1":
        raise ValueError("non-loopback port")
    return int(num)


def configure(src):
    cfg = yaml.safe_load((src / "compose.ha-validation.yml").read_text(encoding="utf8"))
    cfg.pop("x-app", None)
    s = cfg["services"]
    s["gateway"]["volumes"] = [
        (src / "deploy/ha/haproxy.cfg").resolve().as_posix()
        + ":/usr/local/etc/haproxy/haproxy.cfg:ro"
    ]
    s["proxy"] = {
        "image": "ghcr.io/shopify/toxiproxy:2.12.0",
        "ports": [
            "127.0.0.1::8474",
            "127.0.0.1::3306",
            "127.0.0.1::6379",
            "127.0.0.1::5672",
        ],
    }
    for key, svc in s.items():
        svc["labels"] = {"io.otterops.lab": "isolated"}
        if key not in ("api1", "api2", "publisher", "worker", "init", "fixture"):
            continue
        svc.pop("build", None)
        svc["image"] = os.getenv("LAB_IMAGE", "otterops-owlet:lab")
        if key in ("init", "fixture"):
            continue
        env = svc["environment"] = dict(svc["environment"])
        for k, v in [
            ("MYSQL_DSN", "mysql:"),
            ("REDIS_ADDR", "redis:"),
            ("RABBITMQ_URL", "rabbitmq:"),
        ]:
            env[k] = env[k].replace(v, "proxy:")
        env.update(
            OTTER_METRICS_ADDR=":9091",
            OTEL_EXPORTER_OTLP_ENDPOINT="http://collector:4318",
        )
        svc["volumes"] = ["ha-media:/var/lib/owlet-video", "./logs:/signals"]
        svc["entrypoint"] = [
            "/bin/sh",
            "-c",
            f"exec /usr/local/bin/owlet-video {svc['command'][0]} >>/signals/{key}.log 2>&1",
        ]
        svc.pop("command")
    (WORK / "logs").mkdir(exist_ok=True, parents=True)
    FILE.write_text(yaml.safe_dump(cfg), encoding="utf8")


def req(url, body=None, headers=None, method=None):
    data = None if body is None else json.dumps(body).encode()
    with urlopen(
        Request(
            url,
            data,
            dict({"Content-Type": "application/json"}, **(headers or {})),
            method=method,
        ),
        timeout=3,
    ) as r:
        return r.read()


def up(src):
    if subprocess.check_output(
        [
            "docker",
            "ps",
            "-aq",
            "--filter",
            "label=com.docker.compose.project=" + PROJECT,
        ]
    ).strip():
        raise RuntimeError("Lab already exists. Archive evidence before running down.")
    configure(src)
    dc("up", "-d", "--wait", "mysql", "redis", "rabbitmq", "proxy")
    setup_proxies()
    dc("run", "--rm", "init")
    raw = dc("run", "--rm", "fixture")
    fixture = json.loads(raw[raw.index("{") :])
    (WORK / "fixture.json").write_text(json.dumps(fixture))
    dc("up", "-d", "api1", "api2", "publisher", "worker", "gateway")
    print("Ready", port("gateway", 8080))


def setup_proxies():
    proxy = f"http://127.0.0.1:{port('proxy', 8474)}/proxies"
    for attempt in range(30):
        try:
            current = json.loads(req(proxy))
            break
        except OSError:
            if attempt == 29:
                raise
            time.sleep(1)
    for name, n in [("mysql", 3306), ("redis", 6379), ("rabbitmq", 5672)]:
        target = {"name": name, "listen": f"0.0.0.0:{n}", "upstream": f"{name}:{n}"}
        if name not in current:
            req(proxy, target)
        elif (
            not current[name]["enabled"]
            or current[name]["toxics"]
            or current[name]["upstream"] != target["upstream"]
        ):
            raise RuntimeError(f"Review existing proxy state for {name}")


def guard():
    rows = (
        subprocess.check_output(
            [
                "docker",
                "ps",
                "-a",
                "--filter",
                "label=com.docker.compose.project=" + PROJECT,
                "--format",
                '{{.Label "io.otterops.lab"}}',
            ]
        )
        .decode()
        .splitlines()
    )
    if not rows or set(rows) != {"isolated"}:
        raise ValueError("refusing unmarked stack")


def control(fault, on, proxy, delay=95):
    if fault in ("api", "worker", "publisher"):
        service = "api1" if fault == "api" else fault
        subprocess.run(
            [
                "docker",
                "stop" if on else "start",
                *(["-t", "0"] if on else []),
                container(service),
            ],
            check=True,
            stdout=subprocess.DEVNULL,
        )
    elif fault in ("redis", "mysql"):
        url = proxy + "/" + fault + "/toxics"
        if on:
            req(
                url,
                {
                    "name": "delay",
                    "type": "latency",
                    "stream": "downstream",
                    "attributes": {"latency": delay},
                },
            )
        else:
            req(url + "/delay", method="DELETE")
    elif fault == "rabbitmq":
        req(proxy + "/rabbitmq", {"enabled": not on})
    elif fault not in ("healthy", "burst"):
        raise ValueError(fault)


def local_settings(service):
    return yaml.safe_load(FILE.read_text(encoding="utf8"))["services"][service][
        "environment"
    ]


def dbconnect():
    settings = local_settings("mysql")
    db = pymysql.connect(
        host="127.0.0.1",
        port=port("mysql", 3306),
        user=settings["MYSQL_USER"],
        password=settings["MYSQL_PASSWORD"],
        database=settings["MYSQL_DATABASE"],
        autocommit=True,
        read_timeout=4,
    )
    c = db.cursor()
    c.execute("SELECT purpose FROM ha_validation_marker WHERE id=1")
    if c.fetchone() != ("owlet-ha-validation-v1",):
        raise ValueError("wrong db")
    return db


def latency(kind, p):
    t = time.monotonic()
    with socket.create_connection(("127.0.0.1", p), 0.65) as s:
        if kind == "redis":
            s.sendall(b"*1\r\n$4\r\nPING\r\n")
        if kind == "rabbitmq":
            s.sendall(b"AMQP\x00\x00\x09\x01")
        if not s.recv(128):
            raise OSError("no reply")
    return round(1000 * (time.monotonic() - t), 2)


def container(service):
    if service not in ("api1", "worker", "publisher"):
        raise ValueError("invalid service")
    cid = dc("ps", "--all", "-q", service).strip()
    if not cid or len(cid.splitlines()) != 1:
        raise RuntimeError("ambiguous container")
    return cid


def trial(fault, duration=22, *, batch=None, delay=95, output=None, trial_id=None):
    if fault not in FAULTS:
        raise ValueError(fault)
    guard()
    db = dbconnect()
    cur = db.cursor()
    proxy = f"http://127.0.0.1:{port('proxy', 8474)}/proxies"
    stats = f"http://127.0.0.1:{port('gateway', 8404)}/stats;csv"
    url = f"http://127.0.0.1:{port('gateway', 8080)}"
    mq = f"http://127.0.0.1:{port('rabbitmq', 15672)}/api/queues/%2F/owlet.core.action_changed"
    deps = {
        k: port("proxy", v)
        for k, v in [("mysql", 3306), ("redis", 6379), ("rabbitmq", 5672)]
    }
    creds = json.loads((WORK / "fixture.json").read_text())["credentials"]
    broker = local_settings("rabbitmq")
    auth = base64.b64encode(
        (
            broker["RABBITMQ_DEFAULT_USER"] + ":" + broker["RABBITMQ_DEFAULT_PASS"]
        ).encode()
    ).decode()
    trialid = trial_id or "LAB-" + uuid.uuid4().hex[:8]
    cur.execute("select coalesce(min(video_id),10000)-1 from interaction_action")
    target_video = int(cur.fetchone()[0])
    writes = {}
    points = []
    start = time.time()
    t0 = time.monotonic()

    def elapsed():
        return round(time.monotonic() - t0, 2)

    def http(seq):
        since = time.monotonic()
        try:
            write = seq % 4 == 0
            user = creds[(seq // 4) % 9500 + 100]
            key = trialid + "-" + str(seq)
            video = target_video
            path = (
                f"/api/v1/videos/{video}/favorite"
                if write
                else "/api/v1/videos?sort=latest"
            )
            data = json.loads(
                req(
                    url + path,
                    headers={"Cookie": user["cookie"], "Idempotency-Key": key},
                    method="PUT" if write else "GET",
                )
            )
            if write:
                if not data.get("favorited"):
                    return False, 0
                uid = user["user_id"]
                eid = str(
                    uuid.uuid5(
                        uuid.NAMESPACE_OID,
                        f"action.request:{uid}:{video}:FAVORITE:{key}",
                    )
                )
                writes[eid] = (
                    str(uuid.uuid5(uuid.NAMESPACE_OID, "action.apply:" + eid)),
                    uid,
                    video,
                    since,
                )
            return True, (time.monotonic() - since) * 1000
        except (OSError, ValueError):
            return False, 0

    def audit():
        pending = []
        if writes:
            cur.execute(
                "select id from processed_events where id in %s",
                (tuple(w[0] for w in writes.values()),),
            )
            receipts = {r[0] for r in cur.fetchall()}
            pending = [w for w in writes.values() if w[0] not in receipts]
        return pending

    def snapshot():
        row = {}
        for kind, num in deps.items():
            try:
                row[kind] = latency(kind, num)
            except OSError:
                row[kind] = 1000
        try:
            q = json.loads(
                req(
                    mq,
                    headers={"Authorization": "Basic " + auth},
                )
            )
            row.update(
                ready=q["messages_ready"],
                unacked=q["messages_unacknowledged"],
                consumers=q["consumers"],
            )
        except (OSError, KeyError):
            pass
        lines = req(stats).decode().lstrip("# ").splitlines()
        row["apis"] = sum(
            x["status"].startswith("UP")
            for x in csv.DictReader(lines)
            if x["pxname"] == "apis" and x["svname"] in ("api1", "api2")
        )
        cur.execute(
            "SELECT COUNT(*),COALESCE(TIMESTAMPDIFF(SECOND,MIN(created_at),UTC_TIMESTAMP()),0) FROM outboxes WHERE published_at IS NULL"
        )
        row["outbox"], row["oldest"] = map(int, cur.fetchone())
        row["overdue"] = sum(time.monotonic() - w[3] > 5 for w in audit())
        return row

    onset = repair = verified = 0
    seq = 0
    active = False
    try:
        with ThreadPoolExecutor(12) as pool:
            while elapsed() < duration + 65:
                tick = time.monotonic()
                if (len(points) >= 12 if batch else elapsed() >= 7) and not onset:
                    if batch and (
                        not writes
                        or any(
                            p["success"] < 100 or p["apis"] != 2 for p in points[-3:]
                        )
                    ):
                        raise RuntimeError("unhealthy preflight")
                    onset = elapsed()
                    active = True
                    control(fault, True, proxy, delay)
                if active and elapsed() >= duration + onset:
                    repair = elapsed()
                    control(fault, False, proxy)
                    active = False
                count = (batch or 8) * (3 if active and fault == "burst" else 1)
                results = list(pool.map(http, range(seq, seq + count)))
                seq += count
                lat = sorted(x[1] for x in results if x[0])
                row = snapshot()
                row.update(
                    t=elapsed(),
                    success=len(lat) * 100 / count,
                    p95=round(lat[math.ceil(0.95 * len(lat)) - 1], 2) if lat else 0,
                    qps=count,
                )
                points.append(row)
                # New probes stay in flight under continuous load. Gate on the
                # pre-repair cohort, and account for every probe after draining.
                if (
                    repair
                    and not verified
                    and not any(w[3] <= t0 + repair for w in audit())
                    and row["success"] == 100
                    and row.get("consumers")
                    and row["apis"] == 2
                    and not row.get("ready")
                    and row["outbox"] <= max(2, count // 4)
                ):
                    verified = elapsed() - repair
                report = {
                    "id": trialid,
                    "origin": "Compose",
                    "start": int(start * 1000),
                    "truth": "healthy" if fault == "burst" else fault,
                    "onset": onset,
                    "repair": repair,
                    "verify": round(verified, 2),
                    "writes": len(writes),
                    "mismatch": -1,
                    "points": points,
                }
                if batch:
                    report.update(
                        scenario=fault,
                        delay_ms=delay if fault in ("mysql", "redis") else 0,
                        planned_seconds=duration,
                    )
                save(report, output)
                if verified and elapsed() > repair + (1 if batch else 8):
                    break
                time.sleep(max(0, (0.25 if batch else 1) - (time.monotonic() - tick)))
    finally:
        if active:
            control(fault, False, proxy)
    deadline = time.monotonic() + 30
    while audit() and time.monotonic() < deadline:
        time.sleep(0.3)
    missing = len(audit())
    for eid, (_, uid, vid, _) in writes.items():
        cur.execute(
            "SELECT COUNT(*) FROM outboxes o JOIN interaction_action a ON a.user_id=%s AND a.video_id=%s AND a.action_type='FAVORITE' AND a.status=1 WHERE o.id=%s AND o.published_at IS NOT NULL",
            (uid, vid, eid),
        )
        missing += int(cur.fetchone()[0] != 1)
    cur.execute(
        "SELECT favorite_count,(SELECT count(*) FROM interaction_action WHERE video_id=%s AND action_type='FAVORITE' AND status=1) FROM video_stat WHERE video_id=%s",
        (target_video, target_video),
    )
    a, b = cur.fetchone()
    report["mismatch"] = missing + int(a != b)
    save(report, output)
    db.close()
    print(
        trialid,
        fault,
        "writes",
        len(writes),
        "mismatch",
        report["mismatch"],
        "verified",
        verified,
        flush=True,
    )
    if not verified or report["mismatch"] or not writes:
        raise RuntimeError("incomplete recovery")


def save(report, output=None):
    path = output or WORK / "runs"
    path.mkdir(exist_ok=True)
    tmp = path / (report["id"] + ".tmp")
    tmp.write_text(json.dumps(report), encoding="utf8")
    os.replace(tmp, tmp.with_suffix(".json"))


if __name__ == "__main__":
    action = sys.argv[1]
    if action == "up":
        up(Path(sys.argv[2]).resolve())
    elif action == "resume":
        guard()
        dc("start", "mysql", "redis", "rabbitmq", "proxy")
        setup_proxies()
        dc("start", "api1", "api2", "publisher", "worker", "gateway")
    elif action == "down":
        guard()
        dc("down", "-v")
    elif action == "sweep":
        for _ in range(int(sys.argv[2])):
            for f in FAULTS:
                trial(f)
    elif action in FAULTS:
        trial(action)
    else:
        raise ValueError(action)
