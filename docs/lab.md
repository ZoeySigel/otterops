# 本机实验操作手册

## 日常演示

使用 [README](../README.md) 的默认启动方式即可回放 95 个样本。若下载 Windows 演示包，解压后双击 OtterOps.exe，保持窗口运行，再访问[配对评测](http://127.0.0.1:8790/#benchmark)。启动前确保 8790 端口空闲。运行时在当前目录下生成 .runtime/audit.jsonl。Ctrl+C 停止进程。

建议将 Owlet Video 副本和 OtterOps 实验栈一起放在本机。2 核 2 GB 的云主机继续跑现有业务，保留重启和突发请求所需的内存。现有短时测量不足以估算整套监控和存储的长期资源占用。实验过程会中断依赖或停止服务，只能在隔离副本上进行。在求职演示时，直接回放无需启动 Docker 或 Kubernetes。

## 实时故障实验

依赖 Docker Desktop Linux 容器、PowerShell 7、Python 3.11+、Go 1.25+、Node 22。使用与 OtterOps 同级的 owlet-video 本地工作目录。实际测试基于 8c02d09 加本机未提交的可靠消息、独立 Publisher 和 HA 验收代码。只有该 Git 提交无法重建实时环境。必须包含 backend/action_outbox.go、backend/tools/hafixture、backend/tools/haload、compose.ha-validation.yml 和 deploy/ha。当前原仓库未修改，远程用户可直接复现离线版本。

```powershell
python -m pip install --target .runtime/lib -r scripts/requirements.txt
python scripts/prepare.py ../owlet-video
python scripts/lab.py up ../owlet-video
./scripts/observe.ps1
./scripts/start.ps1 -Lab -Database
```

prepare.py 只在 .runtime/build 中插入埋点。首次构建后已有 otterops-owlet:lab 镜像时跳过准备步骤。若要重建，先把旧的 .runtime/build 存档。实验版通过 OTEL_EXPORTER_OTLP_ENDPOINT 开启追踪，API 的 PUT 与异步处理阶段共享追踪上下文。Outbox 和消息结构兼容缺少 traceparent 的旧记录。事件 ID、Cookie、用户 ID 不作为指标标签。

另一个终端可运行下面的命令。不要在网页和终端并行操作同一实验栈。

```powershell
python scripts/lab.py worker
python scripts/lab.py publisher
python scripts/lab.py sweep 1
python scripts/capture.py
go run ./cmd/otterbench .runtime/runs
```

每轮 sweep 顺序执行 6 个故障和 2 个对照。sweep 10 可运行扩展实验，遇到核验失败会保留结果并停止。手动启动的实验需在事故中心刷新。网页启动时在故障实验室输入 .runtime/token.local 中的临时令牌。不要把该令牌发给模型。只有本项目隔离的容器和数据库允许被控制。Toxiproxy 的注入在 finally 中撤销，进程被强制终止时需检查代理和副本状态。

运行中的 JSON 样本位于 .runtime/runs，mismatch 为 -1 的记录不计入评测。capture.py 在本地服务与观测栈同时在线时读取截止时刻的 Prometheus 快照、Loki 事件计数和 Tempo 单条示例链路，保留预选字段。缺失的早期观测不做补造。日志和追踪有采样与刷新延迟。重新采集前请备份 experiments/evidence，复现实验时只公开脱敏 JSON。

| 本机端口 | 用途 |
|---|---|
| 8790 | OtterOps REST 与 SSE |
| 19090 / 19093 | Prometheus / Alertmanager |
| 13100 / 13200 | Loki / Tempo |
| 15432 | 实验 PostgreSQL |
| 16443 | 专用 k3d API |
| 18080 / 18572 | k3d 实验期间的 API 与管理端口转发 |

采集与告警组件只绑定本机。Alertmanager 默认保留本地告警，未配置外部通知。带鉴权的 POST /api/v1/alerts/webhook 接收告警并审计，当前调查入口使用实验采样。数据库保存运行手册和审计，实验时序保存在 JSON。未启用公网连续探测。需要时在本地设置 OTTER_PROBE_HOST 为自己的 HTTPS 主机名，再单独运行 python scripts/probe.py，每分钟只向该站点的 /livez 发一次 GET，结果输出到标准输出。

## 恢复已停止的本机实验

本机已创建的 Compose 项目复用原始卷。Toxiproxy 重启后可能丢失转发目标，resume 命令会检查隔离标签、恢复缺失的代理，再启动业务容器。发现已有异常注入时会中止。等待依赖就绪后再启用采集。

```powershell
python scripts/lab.py resume
./scripts/observe.ps1
./scripts/start.ps1 -Lab -Database
```

Owlet 测试会话有效期为四小时。会话过期后先保留所需报告，执行以下重置命令。**down 会删除本实验的 MySQL、Redis、RabbitMQ 和媒体卷。** 仅在放弃实验数据时使用。先停掉使用外部实验网络的采集容器。

```powershell
$env:OTTER_DB_PASSWORD=Get-Content .runtime/db.local
docker compose -f deploy/compose.yml down
python scripts/lab.py down
python scripts/lab.py up ../owlet-video
```

## Kubernetes 单节点演练

首次安装时 Helm 为实验数据库、消息代理与 JWT 分别生成随机凭据。升级时从同命名空间已有的 Secret 读取并复用。请勿公开 Helm 渲染结果、实验目录或集群配置文件。Compose 探针单独读取本地 .runtime/lab.yml 中的服务凭据。

使用 k3d 5.8.3、Helm 3.17.3、kubectl 和 Docker。需要本地已经构建的实验镜像。仅连接 .runtime/kubeconfig 中的 k3d-otterops-lab，不切换默认集群。首次准备时使用下面两行。

```powershell
./scripts/bootstrap-k3d.ps1
./scripts/start.ps1 -Kubernetes
```

本次机器已建好集群并在测试后停止，可以用 `.runtime/k3d.exe cluster start otterops-lab` 恢复。首次初始化的夹具会话同样为四小时。超过有效期需重建专用实验集群和测试夹具。不要复用业务库。

新开终端执行 `./scripts/rollout.ps1`。脚本在实验命名空间升级 Worker，使用 sleep 模拟进程存活但没有启动消费。提交一条收藏并确认消费者归零、队列积压、回执缺失，随后要求输入当前资源版本。测试模式 `-TestApproval` 仅用于本机自动验收。最后将 Helm 期望状态恢复为稳定版本。如果脚本被强制终止，使用指定 kubeconfig 执行 helm upgrade owlet deploy/helm -n otterops-lab --set brokenWorker=false --wait。

恢复接口使用独立的 ServiceAccount 短期令牌，限定实验 Worker，检查标签、镜像、当前错误命令和资源版本，执行 JSON Patch，并 Watch 到 Deployment 就绪。重复和旧审批均被拒绝。API 仅返回副本状态，业务验证由实验脚本继续完成。自动验收时不要同时点击控制台回滚按钮。

## 配对评测

### 免费复核

回放 80 轮只读本地文件。已有 15 例开发数据单独汇总。仓库根目录执行以下命令，报告校验失败会返回非零状态。

```powershell
go run ./cmd/compare -strict
python scripts/report.py --check
```

### 重新付费调用模型

已归档的答案位于 experiments/deepseek。若要对同一批数据重新请求模型，使用 PowerShell 7 在项目根目录运行下列命令。终端隐藏输入密钥，Python 通过标准输入传给评测进程。不要把密钥写入文件、命令行或提交记录。

```powershell
New-Item -ItemType Directory -Force .runtime | Out-Null
go build -o .runtime/deepbench.exe ./cmd/deepbench
python scripts/deepbench.py -count 1
python scripts/deepbench.py
go run ./cmd/compare -repeat -strict
```

首条 Python 命令只跑第一对。第二条跳过已完成的同窗结果，继续跑完其余窗口。只向官方 DeepSeek 接口发送模型请求和余额查询，结果保存在 .runtime/repeat/deepseek。遇到网络故障或预算不足会停止，结构化输出无效按未命中保留。脚本只打印余额和用量，不要公开终端记录。

批量程序按实验日期的峰值非缓存单价保守预留费用，累计保护线为 3.50 元。每笔请求先占用额度，收到用量后再结算，丢失回执时保留预留额。首次调用前要求人民币余额至少 3.60 元，之后定期检查。账本 .runtime/deepbench.micro 在重启后继续生效。此限制只约束该程序，无法约束其他客户端或服务商调价。重跑前核对[官方价格](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/)。历史成本换算沿用实验时段费率。

### 重新注入全部 80 轮

需要已启动且会话有效的隔离 Owlet 副本。先将上次 .runtime/repeat 另行归档，避免与旧观测混用。不要并行运行网页注入或另一批实验。第一行只采集本地观测，第二行会产生模型费用。执行前按上节编译 deepbench。

```powershell
python scripts/heldout.py
python scripts/deepbench.py -fresh
go run ./cmd/compare -fresh -strict
docker compose -p otterops-sandbox -f .runtime/lab.yml stop
```

新样本写入 .runtime/repeat/heldout。固定种子、流量和强度安排见[配对报告](evaluation.md)。断点恢复时保留完整轮次，发现未结束样本时会要求检查中断点。重跑不会覆盖仓库内的原始数据。

## 在线调查与数据库

在仓库根目录运行 `./scripts/start.ps1 -DeepSeek`，隐藏输入密钥。点击「运行调查」后发起真实调用，使用只读工具，最多 8 步、16 次工具调用、120 秒。调查台允许自由选择工具，和配对评测的固定两步协议不同。批量评测的 3.50 元限制不适用于交互调查。关闭窗口停止服务，重新演示可用默认离线启动命令。

其他兼容接口可通过 LLM_BASE_URL、LLM_MODEL、LLM_API_KEY 启用。服务自动在基础地址后拼接 /chat/completions。模型能看到脱敏的指标快照、工具摘要、手册和部分追踪标识。设置 DATABASE_URL 后启动时自动建表和 vector 扩展。另设 EMBEDDING_MODEL 可以索引手册，未配置时使用服务名和 PostgreSQL 全文查询。无数据库时使用本地手册。本次配对实验没有调用 Embedding 接口。
