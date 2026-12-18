"""Exercise only the local broken Worker rollout. Use --test-approval in CI."""

import base64
import json
import os
import subprocess
import sys
import time
import uuid

from lab import WORK, req, save

K = ["kubectl", "--kubeconfig", str(WORK / "kubeconfig"), "-n", "otterops-lab"]


def kube(*args):
    return subprocess.check_output(K + list(args), text=True, encoding="utf8").strip()


def sql(s):
    return kube(
        "exec",
        "mysql-0",
        "--",
        "sh",
        "-c",
        'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u"$MYSQL_USER" "$MYSQL_DATABASE" "$@"',
        "mysql",
        "-N",
        "-B",
        "-e",
        s,
    )


def main():
    if (
        kube("config", "current-context") != "k3d-otterops-lab"
        or kube(
            "config", "view", "--minify", "-o", "jsonpath={.clusters[0].cluster.server}"
        )
        != "https://127.0.0.1:16443"
    ):
        raise ValueError("local k3d only")
    mode = sys.argv[1]
    if mode == "seed":
        raw = kube("exec", "deploy/api", "--", "/usr/local/bin/ha-fixture")
        (WORK / "kube-fixture.json").write_text(raw[raw.index("{") :])
        return
    if mode != "verify":
        raise ValueError("seed | verify")
    cookie = json.loads((WORK / "kube-fixture.json").read_text())["credentials"][500]
    token = os.environ["OTTER_TOKEN"]
    headers = {"Authorization": "Bearer " + token}
    base = "http://127.0.0.1:8790/api/v1/remediations/"
    status = json.loads(req(base + "worker", headers=headers))
    if status["version"] != "broken":
        raise ValueError("expected simulated broken release")
    key = "lab-" + uuid.uuid4().hex
    uid = cookie["user_id"]
    video = int(sql("SELECT coalesce(min(video_id),10000)-1 FROM interaction_action"))
    eid = uuid.uuid5(uuid.NAMESPACE_OID, f"action.request:{uid}:{video}:FAVORITE:{key}")
    receipt = uuid.uuid5(uuid.NAMESPACE_OID, "action.apply:" + str(eid))

    def done():
        return (
            sql(
                f"SELECT COUNT(*) FROM processed_events p JOIN interaction_action a ON a.user_id={uid} AND a.video_id={video} AND a.action_type='FAVORITE' AND a.status=1 JOIN video_stat v ON v.video_id=a.video_id AND v.favorite_count=1 WHERE p.id='{receipt}'"
            )
            == "1"
        )

    broker_pass = kube(
        "get", "secret", "owlet-lab", "-o", "jsonpath={.data.RABBITMQ_DEFAULT_PASS}"
    )
    auth = (
        "Basic "
        + base64.b64encode(b"ha_validation:" + base64.b64decode(broker_pass)).decode()
    )

    def queue():
        return json.loads(
            req(
                "http://127.0.0.1:18572/api/queues/%2F/owlet.core.action_changed",
                headers={"Authorization": auth},
            )
        )

    now = time.time()
    result = json.loads(
        req(
            f"http://127.0.0.1:18080/api/v1/videos/{video}/favorite",
            headers={"Cookie": cookie["cookie"], "Idempotency-Key": key},
            method="PUT",
        )
    )
    if not result.get("favorited"):
        raise ValueError("PUT failed")
    points = []

    def sample():
        q = queue()
        points.append(
            {
                "t": round(time.time() - now, 2),
                "ready": q["messages_ready"],
                "consumers": q["consumers"],
                "unacked": q["messages_unacknowledged"],
                "outbox": int(
                    sql("SELECT count(*) FROM outboxes WHERE published_at IS NULL")
                ),
                "apis": int(
                    kube(
                        "get", "deploy", "api", "-o", "jsonpath={.status.readyReplicas}"
                    )
                ),
                "overdue": int(not done()),
            }
        )

    time.sleep(6)
    for _ in range(4):
        sample()
        time.sleep(1)
    if points[-1]["ready"] < 1 or points[-1]["consumers"] != 0 or done():
        raise ValueError("worker outage not reproduced")
    rev = status["revision"]
    print("Observed queue accumulation and missing receipt. Revision", rev, flush=True)
    if (
        "--test-approval" not in sys.argv
        and input("Type the exact revision to approve a lab rollback: ") != rev
    ):
        return
    repair = round(time.time() - now, 2)
    print(req(base + rev + "/approve", {}, headers))
    for _ in range(25):
        sample()
        if points[-1]["consumers"] and not points[-1]["ready"] and done():
            break
        time.sleep(1)
    else:
        raise RuntimeError("recovery incomplete")
    save(
        {
            "id": "K8S-" + rev,
            "origin": "k3d",
            "start": int(now * 1000),
            "truth": "worker",
            "onset": 0,
            "repair": repair,
            "verify": round(time.time() - now - repair, 2),
            "writes": 1,
            "mismatch": 0,
            "points": points,
        }
    )
    print("Consumer registered, queue empty, receipt, favorite and count verified.")


if __name__ == "__main__":
    main()
