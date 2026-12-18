import { useEffect, useState } from "react";
import {
  ArrowUpRight,
  Check,
  ChartNoAxesCombined,
  Download,
  RefreshCw,
  X,
} from "lucide-react";
import "./comparison.css";
type Group = {
  Correct: number;
  FaultHits: number;
  FalsePositives: number;
  ControlHits: number;
  Requests: number;
  Input: number;
  Output: number;
  Cost: number;
  P95ms: number;
  Invalid: number;
  Abstained: number;
};
type Prediction = {
  Root: string;
  Millis: number;
  Cost: number;
  Input: number;
  Output: number;
  Valid: boolean;
  Answer: {
    Summary: string;
    Counter: string;
    Next: string;
    Citations: string[];
  };
};
type Pair = {
  ID: string;
  Truth: string;
  Scenario: string;
  Prediction: Record<string, Prediction>;
  Writes: number;
  Verify: number;
  Mismatch: number;
  Cutoff: number;
  Digest: string;
};
type Results = {
  Groups: Record<string, Group>;
  Pairs: Pair[];
  OnlyC: number;
  OnlyD: number;
  Neither: number;
  Both: number;
  Verified: number;
  Faults: number;
  Controls: number;
  Model: string;
};
const groups = ["A", "B", "C", "D"];
const titles = [
  "静态阈值",
  "动态基线 + 拓扑",
  "DeepSeek + 观测",
  "DeepSeek + 拓扑与手册",
];
const percent = (n: number, total: number) =>
  total ? ((n * 100) / total).toFixed(2) + "%" : "—";
const differ = (r: Pair) => r.Prediction.C.Root !== r.Prediction.D.Root;
function exportPairs(rows: Pair[]) {
  const link = document.createElement("a");
  const header =
    "ID,scenario,truth,A,B,C,D,C_ms,D_ms,C_CNY,D_CNY,writes,mismatch,verify_s,cutoff_s,window_sha256";
  const data = rows.map(
    ({
      ID,
      Scenario,
      Truth,
      Prediction: p,
      Writes,
      Mismatch,
      Verify,
      Cutoff,
      Digest,
    }) =>
      [
        ID,
        Scenario,
        Truth,
        ...groups.map((k) => p[k].Root),
        p.C.Millis,
        p.D.Millis,
        p.C.Cost.toFixed(8),
        p.D.Cost.toFixed(8),
        Writes,
        Mismatch,
        Verify,
        Cutoff,
        Digest,
      ].join(","),
  );
  link.href = URL.createObjectURL(
    new Blob([[header, ...data].join("\r\n")], { type: "text/csv" }),
  );
  link.download = "otterbench-pairs.csv";
  link.click();
  URL.revokeObjectURL(link.href);
}
export function Comparison({
  onOpen,
  selected,
}: {
  onOpen: (id: string) => void;
  selected: string;
}) {
  const [report, setReport] = useState<Results>();
  const [id, setId] = useState(selected);
  const [problem, setProblem] = useState(false);
  const [mode, change] = useState("all");
  const [scenario, filter] = useState("all");
  const refresh = () =>
    fetch("/api/v1/benchmarks/paired")
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((data) => {
        setReport(data);
        setProblem(false);
      })
      .catch(() => setProblem(true));
  useEffect(() => {
    void refresh();
  }, []);
  if (problem)
    return (
      <section className="panel pad">
        配对证据校验失败或服务不可用。 <button onClick={refresh}>重试</button>
      </section>
    );
  if (!report?.Pairs.length)
    return (
      <section className="panel pad">
        暂无完整的配对报告。 <button onClick={refresh}>刷新</button>
      </section>
    );
  const { Pairs, Groups: g, Faults, Controls, OnlyC, OnlyD, Verified } = report;
  const rows = Pairs.filter(
    (r) =>
      (scenario === "all" || r.Scenario === scenario) &&
      (mode === "all" ||
        (mode === "diff" ? differ(r) : r.Prediction.D.Root !== r.Truth)),
  );
  const row = rows.find((r) => r.ID === id) || rows.find(differ) || rows[0];
  const delta = ((g.D.Correct - g.C.Correct) * 100) / Pairs.length;
  return (
    <div className="stack paired">
      <section className="panel">
        <div className="panelTop">
          <h3>
            <ChartNoAxesCombined />
            配对评测 · {report.Model}
          </h3>
          <div className="controls">
            <button onClick={refresh} aria-label="更新配对结果">
              <RefreshCw />
            </button>
            <button onClick={() => exportPairs(Pairs)}>
              <Download />
              导出 CSV
            </button>
          </div>
        </div>
        <div className="metricsBand">
          <div>
            <small>真实实验</small>
            <b>
              {Pairs.length}
              <small> 轮</small>
            </b>
            <span>
              {Faults} 故障 · {Controls} 对照
            </span>
          </div>
          <div>
            <small>D 相对 C 的准确率变化</small>
            <b className={delta >= 0 ? "good" : "warn"}>
              {delta >= 0 ? "+" : ""}
              {delta.toFixed(2)}
              <small> 个百分点</small>
            </b>
            <span>
              仅 D 命中 {OnlyD} · 仅 C 命中 {OnlyC}
            </span>
          </div>
          <div>
            <small>两组估算费用</small>
            <b>¥{(g.C.Cost + g.D.Cost).toFixed(4)}</b>
            <span>{g.C.Requests + g.D.Requests} 次 API 调用</span>
          </div>
          <div>
            <small>恢复及对账通过</small>
            <b>
              {Verified}
              <small> / {Pairs.length}</small>
            </b>
            <span>本机 Compose · 隔离副本</span>
          </div>
        </div>
        <div className="scoreTable">
          {groups.map((k, i) => (
            <div key={k}>
              <span>
                <code>{k}</code>
                {titles[i]}
              </span>
              <div className="track">
                <div style={{ width: percent(g[k].Correct, Pairs.length) }} />
              </div>
              <strong>{percent(g[k].Correct, Pairs.length)}</strong>
              <small>
                故障 {g[k].FaultHits}/{Faults}
              </small>
              <small>
                对照 {g[k].ControlHits}/{Controls}
              </small>
              <small>
                {i < 2
                  ? "本地计算"
                  : "P95 " + (g[k].P95ms / 1000).toFixed(2) + " s"}
              </small>
            </div>
          ))}
        </div>
        <p className="note">
          各组只看修复前观测。D 在 C 的摘要上加入 B 的排序、信号、拓扑和手册。
          准确率包含正常对照，{g.C.Invalid + g.D.Invalid}{" "}
          份无效回答计错。历史回放免费，费用按采集时段与缓存用量估算。
        </p>
      </section>
      <section className="panel">
        <div className="panelTop">
          <h3>
            逐轮对比 <code>{rows.length}</code>
          </h3>
          <div className="controls">
            <select
              aria-label="场景筛选"
              value={scenario}
              onChange={(e) => filter(e.target.value)}
            >
              <option value="all">全部场景</option>
              {[...new Set(Pairs.map((x) => x.Scenario))].sort().map((k) => (
                <option key={k}>{k}</option>
              ))}
            </select>
            <select
              aria-label="结论筛选"
              value={mode}
              onChange={(e) => change(e.target.value)}
            >
              <option value="all">全部结论</option>
              <option value="diff">C / D 分歧</option>
              <option value="miss">D 未命中</option>
            </select>
          </div>
        </div>
        {row ? (
          <>
            <div className="pairNav">
              <select
                aria-label="评测案例"
                value={row.ID}
                onChange={(e) => setId(e.target.value)}
              >
                {rows.map((x) => (
                  <option key={x.ID} value={x.ID}>
                    {x.ID} · {x.Scenario}
                  </option>
                ))}
              </select>
              <span>
                真实标签 <b>{row.Truth}</b>
              </span>
              <span>观测截止 +{row.Cutoff}s</span>
              <button onClick={() => onOpen(row.ID)}>
                打开时间线
                <ArrowUpRight />
              </button>
            </div>
            <div className="sideBySide">
              {["C", "D"].map((k) => {
                const p = row.Prediction[k],
                  match = p.Valid && p.Root === row.Truth;
                return (
                  <article key={k}>
                    <h3>
                      <code>{k}</code>
                      {p.Root}
                      <span className={match ? "good" : "warn"}>
                        {match ? <Check /> : <X />}
                        {match ? "命中" : "未命中"}
                      </span>
                    </h3>
                    <p>
                      {p.Answer.Summary ||
                        "模型输出未通过校验，按未命中计分。未用本地规则补分。"}
                    </p>
                    {p.Valid && (
                      <details>
                        <summary>查看反证与建议</summary>
                        <p>{p.Answer.Counter}</p>
                        <p>{p.Answer.Next}</p>
                        <code>{p.Answer.Citations?.join(", ")}</code>
                      </details>
                    )}
                    <small>
                      {p.Millis} ms · {p.Input + p.Output} tokens · ¥
                      {p.Cost.toFixed(5)}
                    </small>
                  </article>
                );
              })}
            </div>
            <p className="note">
              摘要 SHA-256 · <code>{row.Digest}</code>
            </p>
          </>
        ) : (
          <p className="note">没有符合条件的记录。</p>
        )}
      </section>
    </div>
  );
}
