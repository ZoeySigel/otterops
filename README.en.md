# OtterOps

OtterOps investigates asynchronous failures in a video service. A successful HTTP response can precede the final database write by tens of seconds. The console tracks durable intents, broker delivery, consumer activity and transactional receipts.

![Investigation console](docs/console.png)

[Walkthrough with Chinese captions](docs/OtterOps.mp4) · [Paired evaluation](docs/evaluation.md) · [CSV](docs/paired.csv) · [Local lab](docs/lab.md)

## Replay

Use Go 1.25+ and Node 22. From the repository root, run the following commands.

```sh
cd web
npm ci
npm run build
cd ..
go run ./cmd/otterops
```

Open [the loopback console](http://127.0.0.1:8790). Replay requires no credentials, Docker daemon or database. The console is in Chinese. Choose HA-001 to inspect a consumer outage, then HA-002 for a stalled publisher. LAB-55d4ff9e contains archived Prometheus, Loki and Tempo evidence. K8S-1266 shows a real single-node rollback drill with a simulated faulty process.

## Evaluation

Run `go test ./...` and `python scripts/report.py --check` to validate the archived results offline. The [comparison console](http://127.0.0.1:8790/#benchmark) covers 60 fresh fault injections and 20 healthy controls, separate from the [15 development cases](docs/benchmark.md). All 6,476 accepted writes reconciled after recovery.

Static thresholds scored 76/80 and dynamic detection with topology scored 80/80. DeepSeek Flash scored 58/80 with pre-repair observations alone and 79/80 with additional detector candidates, signals, topology and a runbook. One invalid completion counted as a miss. The paired improvement of 26.25 percentage points measures the effect of supplying this evidence bundle to the model. Local detection alone still scored higher in this single-fault lab.

The optional Docker lab depends on the HA-enabled Owlet checkout described in the lab notes. It stages an instrumented copy under .runtime and leaves the original business repository untouched. The default server has no remediation privileges. Never expose the demo cluster, lab credentials or diagnostics API to the public internet.
