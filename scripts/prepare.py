"""Build an isolated, instrumented copy. Never change the source checkout."""

import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
STAGE = ROOT / ".runtime/build"


def patch(name, anchor, replacement):
    path = STAGE / name
    data = path.read_text(encoding="utf8")
    if data.count(anchor) != 1:
        raise RuntimeError(f"Incompatible Owlet source: {name} ({anchor})")
    path.write_text(data.replace(anchor, replacement), encoding="utf8")


def build(src):
    # Only stage source files. Ignore local config, binaries and test artifacts.
    if not (src / "backend/action_outbox.go").is_file():
        raise RuntimeError("Owlet HA checkout with durable action support required")
    if STAGE.exists():
        raise RuntimeError("Use a new build directory or archive .runtime/build first")
    for p in (src / "backend").rglob("*"):
        rel = p.relative_to(src / "backend")
        if rel.parts[0] not in ["internal", "tools"] and len(rel.parts) > 1:
            continue
        if not p.is_file() or p.suffix not in [".go", ".mod", ".sum", ".sql"]:
            continue
        (STAGE / rel).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(p, STAGE / rel)
    patch(
        "internal/application/interaction/service.go",
        "type ActionChangedEvent struct {",
        'type ActionChangedEvent struct {\n TraceParent string `json:"traceparent,omitempty"`',
    )
    patch(
        "main.go",
        "if err := startProfiler(ctx, mode);",
        "defer setupSignals(ctx,mode)()\n if err := startProfiler(ctx, mode);",
    )
    patch("main.go", "a.coreRoutes(r)", "r.Use(traceHTTP)\n a.coreRoutes(r)")
    patch(
        "core.go",
        'metrics.RunServer(ctx, "127.0.0.1:9091")',
        "metrics.RunServer(ctx, metricsAddr())",
    )
    patch(
        "action_outbox.go",
        "raw, err := json.Marshal(changed)",
        'ctx, done := stage(ctx, "outbox.accept", &changed.TraceParent)\n defer done()\n raw, err := json.Marshal(changed)',
    )
    patch(
        "action_outbox.go",
        "receipt := uuid.NewSHA1",
        'ctx, done := stage(ctx, "worker.apply", &changed.TraceParent)\n defer done()\n receipt := uuid.NewSHA1',
    )
    patch(
        "action_outbox.go",
        "return r.app.db.WithContext(work).Transaction",
        "err := r.app.db.WithContext(work).Transaction",
    )
    patch(
        "action_outbox.go",
        "return err\n\t})\n}",
        "return err\n\t})\n if err==nil { e2e.Observe(time.Since(changed.OccurredAt).Seconds()) };return err\n}",
    )
    patch("action_outbox.go", '"context"', '"context"\n "time"')
    patch(
        "worker.go",
        "return a.core.mq.PublishActionChanged(ctx, &changed)",
        'ctx, done := stage(ctx, "publisher.relay", &changed.TraceParent)\n defer done()\n return a.core.mq.PublishActionChanged(ctx, &changed)',
    )
    patch(
        "worker.go",
        "err := a.publishOutboxBatch(batchCtx, ch, confirm, returned, rows)",
        "started:=time.Now()\n err := a.publishOutboxBatch(batchCtx, ch, confirm, returned, rows)\n publishDuration.Observe(time.Since(started).Seconds())",
    )
    shutil.copyfile(ROOT / "deploy/owlet/signals.go.txt", STAGE / "otter_signals.go")

    def run(*args, **opts):
        subprocess.run(args, cwd=STAGE, check=True, **opts)

    run(
        "go",
        "get",
        "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp@v1.35.0",
    )
    run("go", "test", "-run", "TestReady|TestAction", ".")
    for target, pkg in [
        ("owlet-video", "."),
        ("ha-fixture", "./tools/hafixture"),
        ("haload-linux", "./tools/haload"),
    ]:
        run(
            "go",
            "build",
            "-trimpath",
            "-o",
            str(ROOT / ".runtime" / target),
            pkg,
            env=dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0"),
        )
    (ROOT / ".runtime/Dockerfile.dockerignore").write_text(
        "*\n!owlet-video\n!ha-fixture\n!haload-linux\n"
    )
    shutil.copyfile(src / "deploy/ha/Dockerfile", ROOT / ".runtime/Dockerfile")
    subprocess.run(
        [
            "docker",
            "build",
            "-t",
            "otterops-owlet:lab",
            "-f",
            ".runtime/Dockerfile",
            ".runtime",
        ],
        cwd=ROOT,
        check=True,
    )


if __name__ == "__main__":
    build(Path(sys.argv[1]).resolve())
