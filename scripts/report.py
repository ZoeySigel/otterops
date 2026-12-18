"""Rebuild the public report and paired CSV from strict offline scoring."""

import argparse
import csv
import io
import json
import random
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
groups = "ABCD"


def outcome(row, key):
    p = row["Prediction"][key]
    return int(p["Valid"] and p["Root"] == row["Truth"])


def table(rows):
    buf = io.StringIO()
    w = csv.writer(buf, lineterminator="\n")
    fields = [
        "ID",
        "Scenario",
        "Truth",
        "Writes",
        "Mismatch",
        "Verify",
        "Cutoff",
        "Digest",
    ]
    keys = ["Root", "Valid", "Millis", "Input", "Cached", "Output", "Requests", "Cost"]
    w.writerow(fields + ["A", "B"] + [k + "_" + x for k in "CD" for x in keys])
    for r in rows:
        p = r["Prediction"]
        w.writerow(
            [r[x] for x in fields]
            + [p[k]["Root"] for k in "AB"]
            + [f"{p[k][x]:.8f}" if x == "Cost" else p[k][x] for k in "CD" for x in keys]
        )
    return buf.getvalue()


def report(data):
    rows = data["Pairs"]
    g = data["Groups"]
    if (
        len(rows) != 80
        or data["Pending"]
        or data["Faults"] != 60
        or data["Controls"] != 20
    ):
        raise ValueError("Expected 80 complete pairs")
    scenarios = {
        "api",
        "mysql",
        "redis",
        "rabbitmq",
        "worker",
        "publisher",
        "healthy",
        "burst",
    }
    blocks = []
    for i in range(0, 80, 8):
        block = rows[i : i + 8]
        if {r["Scenario"] for r in block} != scenarios:
            raise ValueError("Expected eight distinct scenarios per block")
        blocks.append(sum(outcome(r, "D") - outcome(r, "C") for r in block))
    rng = random.Random(20261217)
    dist = sorted(sum(rng.choices(blocks, k=10)) * 100 / 80 for _ in range(10000))
    delta = (g["D"]["Correct"] - g["C"]["Correct"]) * 100 / 80
    cost = sum(g[k]["Cost"] for k in "CD")
    requests = sum(g[k]["Requests"] for k in "CD")
    tokens = sum(g[k]["Input"] + g[k]["Output"] for k in "CD")
    lines = [
        f"""# OtterBench · Owlet Video 配对评测

2026-12-17 · 本地 Docker Compose · 60 次单故障与 20 次正常对照 · [逐轮 CSV](paired.csv) · [原始观测](../experiments/heldout) · [模型归档](../experiments/deepseek)

## 拓扑和手册能帮助模型吗？

同一批 80 个窗口，D 比 C 的整体准确率高 **{delta:.2f} 个百分点**。D 独自答对 {data["OnlyD"]} 轮，C 独自答对 {data["OnlyC"]} 轮，两组同时正确 {data["Both"]} 轮，同时失败 {data["Neither"]} 轮。B 独立命中 {g["B"]["Correct"]} 轮，D 命中 {g["D"]["Correct"]} 轮。当前证据支持用 B 自动初筛，用模型解释证据、列出反证和下一步检查。未证明模型能进一步改善 B 的根因排序。

| 方案 | 整体命中 | 故障 Top-1 | 正常命中 | 误报 | 无效输出 | 主动弃答 |
|---|---:|---:|---:|---:|---:|---:|"""
    ]
    for k, name in zip(
        groups,
        ["静态阈值", "动态基线与拓扑", "DeepSeek 与观测摘要", "DeepSeek 与增强证据"],
    ):
        v = g[k]
        lines.append(
            f"| {k} {name} | {v['Correct']}/80 · {v['Correct'] / 80:.2%} | {v['FaultHits']}/60 | {v['ControlHits']}/20 | {v['FalsePositives']}/20 | {v['Invalid']} | {v['Abstained']} |"
        )
    lines.append(f"""
每个窗口只评一个首选根因。按 10 个完整区组有放回抽样一万次，D − C 整体准确率差的描述性 95% 分位区间为 {dist[249]:.2f} 至 {dist[9749]:.2f} 个百分点。每个区组各含 8 种场景一次，组内共享依赖延迟设置。区组数少、强度按顺序递增且共用同一套服务，区间仅描述本批波动，不能外推线上效果。

## 哪些故障容易混淆？

| 场景 | A | B | C | D | C 误判去向 |
|---|---:|---:|---:|---:|---|""")
    for s in sorted(scenarios):
        sub = [r for r in rows if r["Scenario"] == s]
        numbers = " | ".join(
            str(sum(outcome(r, k) for r in sub)) + "/10" for k in groups
        )
        misses = [r["Prediction"]["C"]["Root"] for r in sub if not outcome(r, "C")]
        errors = (
            "、".join(f"{x} × {misses.count(x)}" for x in sorted(set(misses))) or "—"
        )
        lines.append(f"| {s} | {numbers} | {errors} |")
    lines.append(f"""
- [OO-004](../experiments/heldout/OO-004.json) 的 HTTP 请求成功率保持 100%，API 健康副本从 2 降至 1。[C 组](../experiments/deepseek/OO-004-C.json) 提到副本变化却判为正常，[D 组](../experiments/deepseek/OO-004-D.json) 判为 API 降级。
- [OO-043](../experiments/deepseek/OO-043-D.json) 的 D 组第二次请求用满 320 个输出 Token，未通过结构化校验。该轮归为无效并计错，保留用量，无补跑。D 所有未命中编号为 {", ".join(r["ID"] for r in rows if not outcome(r, "D"))}。
- 恢复检查通过 **{data["Verified"]}/80**。累计核对 {data["Writes"]:,} 次受理成功的收藏写入，最终差异 {data["Mismatch"]}。检查包括处理回执、收藏状态及视频计数。该结果不能说明注入期间每次 HTTP 请求都成功。

## 真实模型开销

两组共 {requests} 次带用量回执的推理请求，{tokens:,} Token，估算 **¥{cost:.5f}**。按实验时段的 [DeepSeek Flash 价格](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) 计算，每百万 Token 未命中输入 ¥1、缓存输入 ¥0.02、输出 ¥4。输入列包含缓存，按实际返回的缓存命中数扣减。耗时为每份调查的端到端耗时，包含失败样本，两个组并发运行。

| 组 | 请求 | 输入 | 其中缓存 | 输出 | P50 | P95 | 估算总价 |
|---|---:|---:|---:|---:|---:|---:|---:|""")
    for k in "CD":
        v = g[k]
        lines.append(
            f"| {k} | {v['Requests']} | {v['Input']:,} | {v['Cached']:,} | {v['Output']:,} | {v['P50ms']} ms | {v['P95ms']} ms | ¥{v['Cost']:.5f} |"
        )
    lines.append("""
## 如何复核

在项目根目录运行 `python scripts/report.py --check`。脚本离线调用 `go run ./cmd/compare -strict`，从原始观测重新计算 A/B 和窗口摘要，核对 C/D 的 SHA-256、工具返回、引用和用量，再对比本报告与 CSV。省略 --check 可重新生成两个文件。历史 15 例仅用于[开发回归](benchmark.md)，未进入本表。

1. [调度脚本](../scripts/heldout.py) 固定种子 20261217。每轮预热 12 个采样点，常规批量 4 或 8 次请求，四分之一请求尝试收藏。目标采样间隔 250 ms，实际受同步请求和探针耗时影响。计划注入 7–10 秒。健康组无注入，burst 组仅流量增至三倍，两者均应判为 healthy。
2. 分别停止单个 API 副本、Worker、Publisher，切断 RabbitMQ 代理，或对 Redis、MySQL 注入 45–145 ms 延迟。每轮使用独立视频，撤销干预后等待积压和先前写入恢复，再停流对账。Verify 记录从开始撤销到门槛满足的秒数。控制组同样执行检查。
3. 在修复开始前截断观测。各组共用 B 首次触发后最多 10 秒的截止窗口。A/B 接收完整数值序列。C/D 均通过 inspect_window 读取 13 项指标的前后六点中位数、极值及末值。模型看不到案例编号、注入标签、修复动作和对账结果。独立依赖探针直接暴露局部症状，降低了分类难度。
4. C/D 同用 deepseek-flash、关闭思考、温度 0、相同系统提示。D 额外读取拓扑、异常信号、B 的候选排序和相应手册。组合实验无法分离单项贡献。C/D 不使用向量检索或原始日志。无效输出、弃答均计错。引用校验不能证明每句话都符合事实。
5. 本批只包含已知拓扑上的单一故障，未覆盖多故障并发或陌生服务。回放能复算历史分数。重发请求时模型、缓存及计价可能变化。""")
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("source", nargs="?", type=Path)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    data = json.loads(
        args.source.read_bytes()
        if args.source
        else subprocess.check_output(
            ["go", "run", "./cmd/compare", "-strict"], cwd=ROOT
        )
    )
    for name, text in [
        ("evaluation.md", report(data)),
        ("paired.csv", table(data["Pairs"])),
    ]:
        path = ROOT / "docs" / name
        if args.check:
            if path.read_text(encoding="utf8") != text:
                raise SystemExit(f"stale {name}")
        else:
            path.write_text(text, encoding="utf8", newline="\n")
        print(name, "OK")


if __name__ == "__main__":
    main()
