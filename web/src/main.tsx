import React, { useState, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import {
  ChartNoAxesCombined,
  Box,
  Activity,
  Layers,
  BookOpen,
  ShieldCheck,
  FlaskConical,
  Network,
  Radio,
  ChevronRight,
  ArrowUpRight,
  ChevronDown,
  Database,
  Server,
  Send,
  Inbox,
  Workflow,
  Play,
  Pause,
  RotateCcw,
  Waypoints,
  CheckCircle2,
  ScanSearch,
  LoaderCircle,
  TriangleAlert,
  Clock3,
  Check,
  Terminal,
  BookOpenCheck,
  Search,
  CircleDot,
  ArrowDownToLine,
} from "lucide-react";
import * as ec from "echarts/core";
import { LineChart } from "echarts/charts";
import {
  GridComponent,
  TooltipComponent,
  MarkLineComponent,
  MarkAreaComponent,
} from "echarts/components";
import { SVGRenderer } from "echarts/renderers";
import "./style.css";
import { Comparison } from "./Comparison";
ec.use([
  LineChart,
  GridComponent,
  TooltipComponent,
  MarkLineComponent,
  MarkAreaComponent,
  SVGRenderer,
]);
type Point = Record<string, number>;
type Signal = {
  Key: string;
  Service: string;
  Method: string;
  At: number;
  Value: number;
  Bound: number;
};
type Run = {
  id: string;
  origin: string;
  start: number;
  onset: number;
  repair: number;
  verify: number;
  writes: number;
  mismatch: number;
  truth: string;
  points: Point[];
  Root: string;
  Analysis: {
    At: number;
    Cutoff: number;
    Raw: number;
    Snapshot: Point;
    Signals: Signal[] | null;
    Ranking: { Service: string; Score: number; Evidence: string[] }[] | null;
  };
};
type Book = { service: string; title: string; check: string; action: string };
type Data = {
  cases: Run[];
  books: Book[];
  scores: Point[];
  lab: boolean;
  model: boolean;
  state: string;
};
type Report = {
  Mode: string;
  Tokens: number;
  Millis: number;
  Error: string;
  Answer: {
    Summary: string;
    Counter: string;
    Next: string;
    Root: string;
    Citations: string[];
  };
};
type Step = { Tool: string; Data: unknown };
const pages = [
  "全局概览",
  "服务拓扑",
  "事故中心",
  "调查台",
  "恢复中心",
  "知识库",
  "故障实验室",
];
const icons = [
  ChartNoAxesCombined,
  Network,
  Layers,
  ScanSearch,
  ShieldCheck,
  BookOpen,
  FlaskConical,
];
const names: Record<string, string> = {
  worker: "Worker",
  api: "API",
  publisher: "Publisher",
  redis: "Redis",
  mysql: "MySQL",
  rabbitmq: "RabbitMQ",
  healthy: "正常对照",
  unknown: "待确认",
  outbox: "Outbox",
  storage: "业务表",
};
const labels: Record<string, string> = {
  t: "时间",
  success: "请求成功率",
  p95: "P95 耗时",
  qps: "计划请求",
  ready: "队列积压",
  unacked: "未确认",
  consumers: "消费者",
  outbox: "待投递",
  apis: "API 副本",
  overdue: "超时意图",
  oldest: "最老意图",
  redis: "Redis 探针",
  mysql: "MySQL 探针",
  rabbitmq: "AMQP 探针",
};
const fmt = (x: number) =>
  x === undefined ? "—" : String(Number(x.toFixed(2)));
const end = (r: Run) => r.points[r.points.length - 1].t;
const api = "/api/v1";
const post = async (path: string, body?: object, token?: string) => {
  const res = await fetch(api + path, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-OtterOps": "console",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: JSON.stringify(body || {}),
  });
  if (!res.ok)
    throw Error(
      res.status === 403
        ? "需要启用实验模式及有效令牌"
        : res.status === 409
          ? "已有实验在运行"
          : "请求失败 · " + res.status,
    );
  return res.json();
};
function Logo() {
  return (
    <svg width="36" height="36" viewBox="0 0 40 40" fill="none" aria-hidden>
      <g fill="#70dacb">
        <circle cx="7" cy="12" r="5" />
        <circle cx="33" cy="12" r="5" />
        <path d="M3 22C3 1 37 1 37 22Q37 32 20 36Q3 32 3 22Z" />
      </g>
      <g fill="#112638">
        <circle cx="12" cy="18" r="2.2" />
        <circle cx="28" cy="18" r="2.2" />
        <path d="M11 25Q13 20 20 21Q27 20 29 25Q25 32 20 30Q15 32 11 25" />
      </g>
      <path d="M17 23H23L20 26Z" fill="#70dacb" />
      <path
        stroke="#70dacb"
        strokeWidth="1.7"
        d="M10 23 1 21M10 26 1 28M30 23 39 21M30 26 39 28"
      />
    </svg>
  );
}
function Timeline({
  r,
  t,
  set,
  playing,
  toggle,
}: {
  r: Run;
  t: number;
  set: (n: number) => void;
  playing: boolean;
  toggle: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const main =
    (
      {
        api: "apis",
        publisher: "outbox",
        mysql: "mysql",
        redis: "redis",
        rabbitmq: "rabbitmq",
      } as Record<string, string>
    )[r.Root] || "ready";
  useEffect(() => {
    const chart = ec.init(ref.current!, undefined, { renderer: "svg" });
    const col = "#8799b2";
    chart.setOption({
      animation: false,
      grid: { left: 42, right: 52, top: 16, bottom: 27 },
      tooltip: {
        trigger: "axis",
        backgroundColor: "#1f3046",
        borderColor: "#425469",
        textStyle: { color: "#f5faff" },
      },
      xAxis: {
        type: "value",
        min: 0,
        max: end(r),
        axisLabel: { color: col, formatter: "{value}s" },
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { show: false },
      },
      yAxis: [
        {
          type: "value",
          min: 0,
          minInterval: 1,
          axisLabel: { color: col },
          splitNumber: 3,
          splitLine: { lineStyle: { color: "#283747", type: "dashed" } },
        },
        {
          type: "value",
          min: 0,
          max: 100,
          interval: 50,
          axisLabel: { color: col, formatter: "{value}%" },
          splitLine: { show: false },
        },
      ],
      series: [
        {
          name: labels[main],
          type: "line",
          data: r.points.map((p) => [p.t, p[main] ?? null]),
          symbol: "none",
          lineStyle: { width: 2.5 },
          color: "#ffa373",
          areaStyle: {
            color: new ec.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "#f88a504f" },
              { offset: 1, color: "#f88a5002" },
            ]),
          },
          markArea: r.onset
            ? {
                silent: true,
                itemStyle: { color: "#fdb47c0e" },
                data: [[{ xAxis: r.onset }, { xAxis: r.repair || end(r) }]],
              }
            : undefined,
        },
        {
          name: "请求成功率",
          yAxisIndex: 1,
          type: "line",
          data: r.points.map((p) => [p.t, p.success]),
          symbol: "none",
          color: "#63dac7",
          lineStyle: { width: 2 },
        },
      ],
    });
    const obs = new ResizeObserver(() => chart.resize());
    obs.observe(ref.current!);
    return () => {
      obs.disconnect();
      chart.dispose();
    };
  }, [r, main]);
  return (
    <section className="panel timeline">
      <div className="panelTop">
        <h3>
          <Activity />
          信号对照
        </h3>
        <div className="legend">
          <i />
          {labels[main]}
          <i />
          请求成功率
        </div>
      </div>
      <div className="plot">
        <div ref={ref} className="graph" />
        <div className="pos">
          <span style={{ left: (t / end(r)) * 100 + "%" }} />
        </div>
      </div>
      <div className="player">
        <button aria-label={playing ? "暂停" : "播放"} onClick={toggle}>
          {playing ? <Pause /> : <Play />}
        </button>
        <button aria-label="从头播放" onClick={() => set(0)}>
          <RotateCcw />
        </button>
        <code>+{fmt(t)}s</code>
        <input
          type="range"
          aria-label="回放时间"
          min="0"
          max={end(r)}
          step=".1"
          value={t}
          onChange={(e) => set(+e.target.value)}
        />
        <code>{fmt(end(r))}s</code>
      </div>
    </section>
  );
}
function Topology({ p, r }: { p: Point; r: Run }) {
  const [node, setNode] = useState("");
  const list = [
    ["api", "apis", Server],
    ["outbox", "outbox", Inbox],
    ["publisher", "oldest", Send],
    ["rabbitmq", "ready", Layers],
    ["worker", "consumers", Box],
    ["storage", "overdue", Database],
  ] as const;
  return (
    <section className="panel topo">
      <div className="panelTop">
        <h3>
          <Waypoints />
          收藏写入链路
        </h3>
        <span className="sub">节点快照 · +{fmt(p.t)}s</span>
      </div>
      <div className="flow">
        {list.map(([key, m, Icon]) => {
          const broken =
            r.Root === key &&
            p.t >= r.Analysis.At &&
            (!r.repair || p.t < r.repair + r.verify);
          return (
            <button
              key={key}
              className={broken ? "broken" : ""}
              onClick={() => setNode(node === key ? "" : key)}
            >
              <span>
                <Icon />
              </span>
              <strong>{names[key]}</strong>
              <small>
                {key === "publisher" && p[m] === undefined
                  ? "异步投递"
                  : key === "storage" && p[m] === undefined
                    ? "事务提交"
                    : labels[m] + " " + fmt(p[m])}
              </small>
            </button>
          );
        })}
      </div>
      {node && (
        <p className="explain">
          {names[node]} ·{" "}
          {
            (
              {
                api: "接收收藏请求并持久化意图。",
                outbox: "待投递记录持续增长时检查投递器与代理。",
                publisher: "读取 Outbox 并等待消息发布确认。",
                rabbitmq: "检查 ready 与未确认消息是否同步增加。",
                worker: "从队列消费并写入回执。",
                storage: "业务状态与回执在同一事务内提交。",
              } as Record<string, string>
            )[node]
          }
        </p>
      )}
    </section>
  );
}
function RecoveryControl() {
  const [key, setKey] = useState(""),
    [revision, setRevision] = useState(""),
    [status, setStatus] = useState(""),
    [waiting, lock] = useState(false);
  const inspect = async () => {
    setRevision("");
    lock(true);
    try {
      const res = await fetch(api + "/remediations/worker", {
        headers: { Authorization: "Bearer " + key },
      });
      if (!res.ok) throw Error();
      const current = await res.json();
      if (current.version === "broken") {
        setRevision(current.revision);
        setStatus("检测到实验版 Worker。审批后将恢复为正常消费命令。");
      } else setStatus("当前版本无待回滚变更。");
    } catch {
      setStatus("执行器未启用、凭证无效或集群不可达。");
    } finally {
      lock(false);
    }
  };
  const approve = async () => {
    lock(true);
    try {
      await post("/remediations/" + revision + "/approve", {}, key);
      setStatus("副本已恢复，业务核验请查看实验记录。");
    } catch {
      setStatus("审批失败或版本已变化，请重新检查。");
    } finally {
      lock(false);
      setRevision("");
    }
  };
  return (
    <section className="panel pad">
      <h3>本地 k3d · Worker 变更审批</h3>
      <p>此操作仅对当前实验集群生效，与历史回放独立。{status}</p>
      <div className="controls">
        <input
          className="text"
          placeholder="实验令牌"
          type="password"
          value={key}
          onChange={(e) => {
            setKey(e.target.value);
            setRevision("");
          }}
        />
        <button disabled={!key || waiting} onClick={inspect}>
          检查当前版本
        </button>
        {revision && (
          <button className="primary" disabled={waiting} onClick={approve}>
            批准回滚版本 {revision}
          </button>
        )}
      </div>
    </section>
  );
}
function App() {
  const [d, update] = useState<Data>(),
    [id, select] = useState("HA-001"),
    [page, nav] = useState(window.location.hash === "#benchmark" ? 6 : 3),
    [t, seek] = useState(80),
    [play, playing] = useState(false),
    [error, fail] = useState(""),
    [steps, events] = useState<Step[]>([]),
    [report, result] = useState<Report>(),
    [running, busy] = useState(false),
    [filter, search] = useState(""),
    [fault, scenario] = useState("worker"),
    [token, auth] = useState("");
  const stream = useRef<EventSource | null>(null);
  const reload = () =>
    fetch(api + "/incidents")
      .then((res) => res.json())
      .then((x: Data) => {
        update(x);
        fail("");
      })
      .catch(() => fail("无法加载事故记录，请检查本地服务。"));
  useEffect(() => {
    void reload();
    return () => stream.current?.close();
  }, []);
  useEffect(() => {
    if (d?.state === "running") {
      const timer = setInterval(reload, 2500);
      return () => clearInterval(timer);
    }
  }, [d?.state]);
  useEffect(() => {
    const follow = () => nav(window.location.hash === "#benchmark" ? 6 : 3);
    window.addEventListener("hashchange", follow);
    return () => window.removeEventListener("hashchange", follow);
  }, []);
  useEffect(() => {
    const url = new URL(window.location.href);
    url.hash = page === 6 ? "benchmark" : "";
    window.history.replaceState(null, "", url);
  }, [page]);
  const r = d?.cases.find((x) => x.id === id) ?? d?.cases[0];
  useEffect(() => {
    if (!play || !r) return;
    const timer = setInterval(() => seek((n) => Math.min(end(r), n + 1)), 100);
    return () => clearInterval(timer);
  }, [play, r]);
  useEffect(() => {
    if (r && t >= end(r)) playing(false);
  }, [t, r]);
  if (!r || !d) return <main>{error || "载入观测记录…"}</main>;
  const f = r.Analysis,
    book = d.books.find((b) => b.service === r.Root)!,
    p = [...r.points].reverse().find((x) => x.t <= t) || r.points[0];
  const pick = (x: Run) => {
    select(x.id);
    seek(x.Analysis.Cutoff);
    playing(false);
    stream.current?.close();
    result(undefined);
    events([]);
    busy(false);
    nav(3);
    fail("");
  };
  const investigate = async () => {
    busy(true);
    events([]);
    result(undefined);
    fail("");
    try {
      const j = await post("/incidents/" + r.id + "/investigations");
      const es = new EventSource(api + "/investigations/" + j.id + "/stream");
      stream.current = es;
      es.addEventListener("tool", (e) =>
        events((old) => [...old, JSON.parse(e.data)]),
      );
      es.addEventListener("report", (e) => {
        result(JSON.parse(e.data));
        busy(false);
        es.close();
      });
      es.onerror = () => {
        fail("调查连接已断开");
        busy(false);
        es.close();
      };
    } catch (e) {
      fail(String(e));
      busy(false);
    }
  };
  const chart = (
    <Timeline
      r={r}
      t={t}
      playing={play}
      set={(n) => {
        seek(n);
        playing(false);
      }}
      toggle={() => {
        if (t >= end(r)) seek(0);
        playing(!play);
      }}
    />
  );
  const topo = <Topology p={p} r={r} />;
  const stats = (
    <div className="panel stats">
      {[
        ["请求成功率", "success", "%"],
        ["P95 耗时", "p95", "ms"],
        ["队列积压", "ready", "条"],
        ["待投递", "outbox", "条"],
      ].map(([label, k, unit]) => (
        <div key={k}>
          <span>{label}</span>
          <b
            className={
              k === "success" && p[k] === 100
                ? "good"
                : (k === "ready" || k === "outbox") && p[k] > 10
                  ? "warn"
                  : ""
            }
          >
            {fmt(p[k])}
            <small>{unit}</small>
          </b>
        </div>
      ))}
    </div>
  );
  const heading =
    r.Root === "worker" || r.Root === "publisher" ? "收藏写入延迟" : book.title;
  const list = (
    <section className="panel pad">
      <div className="panelTop">
        <h3>
          <Layers />
          实验记录
        </h3>
        <button onClick={reload}>刷新</button>
      </div>
      {[...d.cases].reverse().map((x) => (
        <button className="row" key={x.id} onClick={() => pick(x)}>
          <code>{x.id}</code>
          <strong>{names[x.Root]}</strong>
          <span>{x.origin}</span>
          <span>
            {x.Analysis.At ? "+" + fmt(x.Analysis.At) + "s" : "无告警"}
          </span>
          <span className={x.mismatch === 0 ? "good" : "warn"}>
            {x.mismatch < 0 ? "未完成" : x.mismatch ? "对账差异" : "对账通过"}
          </span>
          <ChevronRight />
        </button>
      ))}
    </section>
  );
  const recovery = (
    <section className="panel pad">
      <h3>
        <ShieldCheck />
        恢复核验 · {id}
      </h3>
      <h2>
        {r.mismatch < 0
          ? "等待对账"
          : r.mismatch
            ? "对账未通过"
            : r.repair
              ? "对账通过"
              : "正常对照"}
      </h2>
      <p>{book.action}</p>
      {[
        "注入动作 +" + fmt(r.onset) + "s",
        "恢复动作 +" + fmt(r.repair) + "s",
        "回执核验耗时 " + (r.verify ? fmt(r.verify) + "s" : "未记录"),
        "受理写入 " + r.writes,
        "对账差异 " + (r.mismatch < 0 ? "未知" : r.mismatch),
      ].map((s) => (
        <p key={s} className="fact">
          <CircleDot />
          {s}
        </p>
      ))}
      <p>
        {r.origin === "Owlet HA"
          ? "历史验收按整轮核对业务记录。"
          : "探针按本轮成功收藏核对意图、消费回执及视频计数。"}{" "}
        回放不会修改服务。
      </p>
      <button
        className="primary"
        onClick={() => {
          const a = document.createElement("a");
          a.href = URL.createObjectURL(
            new Blob([JSON.stringify({ incident: r, report }, null, 2)], {
              type: "application/json",
            }),
          );
          a.download = r.id + ".json";
          a.click();
          URL.revokeObjectURL(a.href);
        }}
      >
        <ArrowDownToLine />
        导出复盘记录
      </button>
    </section>
  );
  return (
    <div className="app">
      <aside>
        <div className="brand">
          <Logo />
          OtterOps
        </div>
        <div className="workspace">
          <span>OV</span>
          <div>
            Owlet Video<small>本地实验环境</small>
          </div>
        </div>
        <nav>
          {pages.map((label, i) => {
            const Icon = icons[i];
            return (
              <React.Fragment key={label}>
                {(i === 0 || i === 2 || i === 5) && (
                  <small>
                    {i === 0 ? "观测" : i === 2 ? "事故响应" : "研发工具"}
                  </small>
                )}
                <button
                  onClick={() => nav(i)}
                  className={page === i ? "chosen" : ""}
                >
                  <Icon />
                  {label}
                </button>
              </React.Fragment>
            );
          })}
        </nav>
        <footer>
          <CircleDot /> {d.model ? "模型已配置" : "离线诊断"}
          <code>v0.2</code>
        </footer>
      </aside>
      <div className="body">
        <header>
          <span>Owlet Video</span>
          <ChevronRight />
          {pages[page]}
          <div className="spacer" />
          <label>
            <Clock3 />
            历史回放
            <select
              value={r.id}
              aria-label="选择记录"
              onChange={(e) =>
                pick(d.cases.find((x) => x.id === e.target.value)!)
              }
            >
              {d.cases.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.id} · {names[x.Root]}
                </option>
              ))}
            </select>
          </label>
        </header>
        <main>
          {error && <p className="warn">{error}</p>}
          <div className="intro">
            <div>
              <div className="tag">
                {page === 6 ? (
                  <code>OtterBench · 本机实测</code>
                ) : (
                  <>
                    <code>{r.id}</code>
                    <i />{" "}
                    {new Date(r.start).toLocaleString("zh-CN", {
                      hour12: false,
                    })}{" "}
                    · {r.origin}
                  </>
                )}
              </div>
              <h1>
                {page === 3 ? heading : pages[page]}{" "}
                {page === 3 && (
                  <em className={r.mismatch === 0 ? "ok" : ""}>
                    {r.mismatch === 0 ? <CheckCircle2 /> : <TriangleAlert />}
                    {r.mismatch < 0
                      ? "采集中"
                      : r.mismatch
                        ? "有差异"
                        : "已对账"}
                  </em>
                )}
              </h1>
            </div>
            {page === 3 && (
              <button
                className="primary"
                disabled={running}
                onClick={investigate}
              >
                {running ? <LoaderCircle /> : <ScanSearch />}
                {running ? "调查中" : report ? "重新调查" : "运行调查"}
              </button>
            )}
          </div>
          {page === 3 && (
            <div className="columns">
              <div className="stack">
                {stats}
                {chart}
                {topo}
              </div>
              <div className="stack">
                <section className="panel diagnosis">
                  <div className="panelTop">
                    <h3>
                      <Workflow />
                      根因调查
                    </h3>
                    <code>截至 +{fmt(f.Cutoff)}s</code>
                  </div>
                  <div className="cause">
                    <small>首要候选</small>
                    <h2>{names[r.Root]}</h2>
                    <p>{book.title}</p>
                  </div>
                  <div className="evidence">
                    <h4>
                      观测证据 <code>{f.Signals?.length || 0}</code>
                    </h4>
                    {f.Signals?.map((s) => (
                      <button
                        key={s.Key}
                        onClick={() => {
                          playing(false);
                          seek(s.At);
                        }}
                      >
                        <CircleDot />
                        <div>
                          <strong>{labels[s.Key]}</strong>
                          <small>
                            +{fmt(s.At)}s · {s.Method} · 窗口极值 {fmt(s.Value)}
                          </small>
                        </div>
                        <ArrowUpRight />
                      </button>
                    )) ?? <p>窗口内未检测到持续异常。</p>}
                    {(f.Ranking?.length || 0) > 1 && (
                      <p>
                        其他候选 ·{" "}
                        {f.Ranking?.slice(1)
                          .map((x) => names[x.Service])
                          .join(" / ")}
                      </p>
                    )}
                    <h4>排查建议</h4>
                    <p>{book.check}</p>
                    {steps.map((s, i) => (
                      <details key={i}>
                        <summary>{s.Tool}</summary>
                        <pre>{JSON.stringify(s.Data, null, 2)}</pre>
                      </details>
                    ))}
                    {report && (
                      <div className="answer">
                        <small>
                          {report.Mode === "rules" ? "规则诊断" : "模型诊断"} ·{" "}
                          {report.Millis}ms · {report.Tokens} tokens
                        </small>
                        <p>{report.Error}</p>
                        <strong>{report.Answer.Summary}</strong>
                        <p>{report.Answer.Counter}</p>
                        <p>{report.Answer.Next}</p>
                        <code>{report.Answer.Citations.join(", ")}</code>
                      </div>
                    )}
                  </div>
                  <button className="link" onClick={() => nav(4)}>
                    查看恢复与对账
                    <ChevronRight />
                  </button>
                </section>
                <section className="panel pad">
                  <h3>
                    <Terminal />
                    采样详情
                  </h3>
                  <details>
                    <summary>查看 +{fmt(p.t)}s 原始指标</summary>
                    <pre>{JSON.stringify(p, null, 2)}</pre>
                  </details>
                </section>
              </div>
            </div>
          )}
          {page === 0 && (
            <div className="stack">
              {stats}
              {chart}
              {list}
            </div>
          )}
          {page === 1 && (
            <div className="stack">
              {topo}
              <section className="panel pad">
                <h3>依赖探针</h3>
                {["redis", "mysql", "rabbitmq"].map((k) => (
                  <p key={k}>
                    {names[k]} ·{" "}
                    {p[k] === undefined ? "本轮未采集" : fmt(p[k]) + "ms"}
                  </p>
                ))}
              </section>
              {chart}
            </div>
          )}
          {page === 2 && list}
          {page === 4 && (
            <div className="stack">
              {recovery}
              <RecoveryControl />
              {chart}
            </div>
          )}
          {page === 5 && (
            <>
              <input
                className="text"
                placeholder="搜索服务或处理建议"
                onChange={(e) => search(e.target.value)}
              />
              <div className="grid">
                {d.books
                  .filter((b) =>
                    JSON.stringify(b)
                      .toLowerCase()
                      .includes(filter.toLowerCase()),
                  )
                  .map((b) => (
                    <section key={b.service} className="panel pad">
                      <h3>
                        <BookOpenCheck />
                        {names[b.service]} · {b.title}
                      </h3>
                      <p>{b.check}</p>
                      <p className="good">{b.action}</p>
                    </section>
                  ))}
              </div>
            </>
          )}
          {page === 6 && (
            <div className="stack">
              <Comparison
                selected={id}
                onOpen={(chosen) => {
                  const next = d.cases.find((x) => x.id === chosen);
                  if (next) {
                    pick(next);
                    window.scrollTo(0, 0);
                  } else {
                    void reload();
                  }
                }}
              />
              <h3>全部回放 · 检测表现（含开发样本）</h3>
              <div className="grid">
                {d.scores.map((s, i) => (
                  <section className="panel pad" key={i}>
                    <h3>
                      <FlaskConical />
                      {i ? "B · 动态基线与拓扑" : "A · 静态阈值"}
                    </h3>
                    <h2>
                      {s.Top1} / {s.N} <small>Top-1 命中</small>
                    </h2>
                    <p>
                      Top-3 命中 {s.Top3} · 检出 {s.Detected} · 中位检测时间{" "}
                      {fmt(s.Median)}s
                    </p>
                    <p>
                      对照误报 {s.FalsePositives} / {s.Controls} · {s.Raw}{" "}
                      条信号 → {s.Incidents} 个告警窗口
                    </p>
                  </section>
                ))}
              </div>
              <section className="panel pad">
                <h3>Compose 故障实验</h3>
                <p>
                  仅操作本机隔离副本。每轮包含基线、故障、自动撤销和最终对账。
                  {!d.lab ? "当前服务未启用注入权限。" : d.state}
                </p>
                <div className="controls">
                  <select
                    value={fault}
                    onChange={(e) => scenario(e.target.value)}
                  >
                    {[
                      "worker",
                      "publisher",
                      "api",
                      "mysql",
                      "redis",
                      "rabbitmq",
                      "healthy",
                      "burst",
                    ].map((k) => (
                      <option key={k} value={k}>
                        {names[k] || "流量突增"}
                      </option>
                    ))}
                  </select>
                  <input
                    type="password"
                    className="text"
                    placeholder="实验令牌"
                    value={token}
                    onChange={(e) => auth(e.target.value)}
                  />
                  <button
                    className="primary"
                    disabled={!d.lab || !token || d.state === "running"}
                    onClick={async () => {
                      try {
                        await post("/experiments", { Fault: fault }, token);
                        void reload();
                      } catch (e) {
                        fail(String(e));
                      }
                    }}
                  >
                    启动实验
                  </button>
                </div>
              </section>
              {list}
            </div>
          )}
        </main>
      </div>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
