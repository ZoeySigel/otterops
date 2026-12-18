# OtterOps

**HTTP 请求全部成功，收藏却迟迟没写入业务表。你会先查谁？**

OtterOps 使用 [Owlet Video](https://github.com/ZoeySigel/owlet-video) 的实际故障演练，把请求、Outbox、队列和事务回执放在同一个时间窗口里排查。Go 负责检测和根因排序，React 调查台展示证据，可选的模型通过只读工具进一步调查。

![本机调查台](docs/console.png)

[演示视频](docs/OtterOps.mp4) · [配对实验报告](docs/evaluation.md) · [逐轮 CSV](docs/paired.csv) · [操作手册](docs/lab.md) · [设计与面试材料](docs/design.md) · [English](README.en.md)

## 给大模型增加哪些证据才有用？

在本地对 Owlet Video 执行 60 次故障注入、10 次稳态对照和 10 次三倍突发流量对照。两组 DeepSeek Flash 调查读取同一份修复前观测摘要。D 组还可见 B 的根因候选、异常信号、依赖拓扑和运维手册。模型看不到注入标签。

| 方案 | 故障首选根因正确 | 正常判对 | 整体准确率 |
|---|---:|---:|---:|
| A 静态阈值 | 56/60 | 20/20 | 95.00% |
| B 动态基线与拓扑 | 60/60 | 20/20 | 100.00% |
| C DeepSeek 与观测摘要 | 38/60 | 20/20 | 72.50% |
| D DeepSeek 与增强证据 | 59/60 | 20/20 | 98.75% |

**D 比 C 高 26.25 个百分点，仍比 B 少命中一例。** 单看摘要时，模型把 10 次 API 副本降级全部判为健康，增强后全部识别。OO-043 的 D 组输出未通过校验，原样计错。本批建议用 B 优先定位，模型辅助解释和复核。所有实验使用同一套已知拓扑，尚未验证多重故障和线上泛化。

![C 与 D 调查结果对照](docs/comparison.png)

## 五分钟体验

Windows PowerShell 7、Go 1.25+、Node.js 22。首次编译需要联网安装依赖。后续回放无需云端服务、数据库、Docker 或 API Key。

```powershell
./scripts/start.ps1
```

或者使用跨平台命令，在仓库根目录执行。

```sh
cd web
npm ci
npm run build
cd ..
go run ./cmd/otterops
```

打开 [本地调查台](http://127.0.0.1:8790)。默认只监听回环地址。

1. 在 HA-001 拖到第 80 秒。请求成功率仍是 100%，队列里等着 300 条消息，消费者已归零。
2. 点击「运行调查」，展开 inspect_queue。切到 HA-002，队列很安静，Outbox 却在增长。两次事故需要查不同的进程。
3. 切到 LAB-55d4ff9e，查看 AMQP 连接异常，运行调查并展开 query_prometheus、search_logs 和 get_trace。
4. 选择 K8S-1266，进入恢复中心查看回滚核验。历史回放永远不会触发修复。
5. 打开[故障实验室](http://127.0.0.1:8790/#benchmark)，筛选「C / D 分歧」查看 OO-004，再筛选「D 未命中」核对 OO-043。可以打开时间线、查看模型反证和导出 CSV。

## 架构

```mermaid
flowchart LR
    API --> Outbox --> Publisher --> RabbitMQ --> Worker --> MySQL
    API --> Redis
    API --> Collector
    Worker --> Collector
    Publisher --> Collector
    Collector --> Loki
    Collector --> Tempo
    Prometheus --> Alertmanager
    Prometheus --> Archive
    Loki --> Archive
    Tempo --> Archive
    Probe[收藏探针与队列采样] --> RCA[异常检测与候选排序]
    RCA --> Agent
    Archive --> Agent
    Runbooks --> Agent
    Agent --> UI[调查台]
    UI --> Approval[带版本校验的审批]
    Approval --> Executor[client-go 执行器]
    Executor --> Worker
```

分布式系统可以在多个阶段接受同一次写入。OtterOps 用确定性事件 ID 关联业务意图和回执，使用独立探针验证最终状态。Collector 接收带上下文的异步 Trace 和筛选后的结构化日志。采集栈可按需启动，回放保留脱敏快照。

## 测试与评测

```sh
go test ./...
go vet ./...
go -C cmd/executor test ./...
go run ./cmd/otterbench experiments/fixtures
python scripts/report.py --check
```

运行服务后，进入 web 目录执行 `node smoke.mjs` 验证 Chrome 桌面和手机尺寸下的交互。执行 `node tour.mjs` 可重新采集带中文字幕的演示帧。编译所用依赖锁定在 go.sum 和 package-lock.json。

离线校验需要 Python 3.11+。随仓库提供 80 个新采集窗口、160 份模型调查记录，以及单独统计的 [15 个开发样本](docs/benchmark.md)。默认回放不发起模型请求。需要在线调查时可用 `./scripts/start.ps1 -DeepSeek` 在终端隐藏输入密钥，按调用计费。预算保护、重跑步骤及运行环境见[操作手册](docs/lab.md)。
