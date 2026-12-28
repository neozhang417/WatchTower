# 望塔 Watchtower

Go SDK、Go 服务端和 React 管理台共用此仓库。默认进入被调监控，可切换主调、资源、业务监控、日志管理、Agent 调试、AI 分析、运行监控和告警管理。项目列表中的 InterviewAgent、ZTimer 是允许的上报标识。望塔不会启动业务应用、读取业务日志或扫描其他进程。未接入时相应业务数据可能为空。WatchTower 项目中的 server 表示望塔自身。

## 开发入口

MySQL 访问分为 `dao`（数据库操作）和 `entity`（表映射），统一使用 [GORM 和参数化查询](docs/architecture.md#gorm-与-sql-参数绑定)，启动时按实体创建缺失的表，已有表只补已知缺列。运行方式仍为 `./start.sh`。仅构建后端可在仓库根目录运行 `go build -o bin/watchtower ./server/cmd/watchtower`。前端入口为 `web/src/main.tsx`。

- [目录、依赖方向与扩展步骤](docs/architecture.md)
- [运行配置与默认值](docs/configuration.md)
- [重构前后压测与回归结果](docs/verification.md)
- [接入前检查](#接入前检查)

## 监控与筛选

- 被调按入口、Agent、函数分别统计。点击 Agent 的「下钻函数」按 Trace 和父 Span 查找子调用。主调使用 out 事件，可通过资源 ID 标记下游，操作名标记具体接口。调用数仅由调用事件统计。点击折线图选定时间段，使用返回按钮还原。
- 成功率、失败率、超时率均以未忽略且没有被跳过或取消的调用为分母。按项目、服务、接口和错误码保存忽略规则。失败详情支持批量忽略，规则列表支持撤销。持久规则保留原始事件并单列忽略量。临时排除只影响当前查询。
- 添加筛选中的「监控点」接受逗号分隔的多个事件名，最多 64 个。配合分组及保存视图可管理多个监控项。自定义字段使用 region=east 形式筛选，选择按自定义字段分组后输入 region。SDK 通过 Fields.Extra 传入 Extra{Tags: map[string]string{"region":"east"}, Timeout:true, Retries:2}。字段名以 ASCII 字母或下划线开头，其余可含数字，最长 48 字符，每条最多 16 项，每值最多 512 字节。使用 Metric(ctx, name, value) 上报自定义指标。不同量纲的指标应按名称分别查看。
- 资源页每 5 秒采集 WSL 共享主机与望塔自身进程的 CPU 和内存，业务进程需另行上报 resource 事件。资源 ID 可用作实例或 PID。主机 CPU 以全机为 100%，进程以单逻辑核为 100%。
- 可在启动前指定 WT_EXTRA_PROJECTS='{"Demo":["api","worker"]}' 增加项目及服务。已有库启动时会补充可空的 extra JSON 列。无须重建数据库。

## Agent 调试

选择项目后打开「Agent 调试」。可以按用户、Agent、函数查找最近 50 条匹配链路，或直接输入 Trace ID。列表筛选用于定位链路，进入调用树后按项目、时间和 Trace ID 查询所有节点。日志或调用明细里的「调用树」会定位到相应 Span。选中节点后可只看输入、中间结果、输出或普通日志。快照是日志事件，不增加调用量，记录顺序按时间和入库 ID。

在「动态 DEBUG」选择服务和时长，至少指定用户 ID、Agent、函数之一。条件精确匹配，同一规则内取交集，多条规则取并集。可以手动停止。规则最多持续 60 分钟，仅存于望塔进程内，重启失效。Init 默认每 3 秒同步一次，WATCHTOWER_DYNAMIC_DEBUG=off 可关闭。直接 New 时设置 Config.DynamicDebug 为 true。同步成功后的临时授权最多延续 9 秒，无法覆盖 OFF，不会改变本地输出级别。已全量启用 DEBUG 时，停止临时规则不会关闭原有 DEBUG。

以下示例在 SDK 已初始化后执行。只有显式记录的值才会显示。不要传入真实简历、密钥、模型原始上下文或其他敏感内容。

```go
ctx, finish := wt.Start(ctx, "agent", "Planner")
defer finish(nil)
logger := wt.FromContext(ctx)
if logger.DebugEnabled() {
    _ = logger.Input(map[string]any{"top_k": 3})
    _ = logger.Step("候选排名", []map[string]any{{"doc_id":"demo-1","score":0.91}})
    _ = logger.Output(map[string]any{"hit_count":1})
}
_ = logger.Structured("INFO", "检索结束", map[string]any{"stats":map[string]int{"hits":1}})
```

Input、Step、Output 使用 DEBUG。Structured 支持四档级别。日志关键词会同时查正文和 JSON。SDK 与服务端递归检查常见敏感键和值；未标注的敏感原文无法可靠识别。单条 JSON 最多 64 KiB，最大嵌套深度 32，超限或编码失败返回 ErrPayload。大整数标识建议用字符串，避免浏览器精度损失。默认沿用日志的 30 天保留和可选磁盘缓存策略。单条链路最多展示前 1000 条事件，正文和 JSON 合计最多 8 MiB。父节点缺失或仅收到日志时会标注。没有真实业务接入时可以运行以下隔离测试验证。

## 业务排障

这些能力在望塔仓库内独立验证。真实服务在安装埋点前不会自动生成业务结果、检索决策、计划记录或浏览器回执。

### 采集诊断与服务名

在「运行监控」查看本次望塔启动以来的接收和拒收批次数、最近上报时间及原因。重试计入接收批次，入库量仍按批次 ID 去重。每个被拒批次记录首个校验错误，不留请求正文或任意来源字符串。无法识别项目的拒收在各项目中共享显示。若完全没有接收记录，还需核查 SDK 配置和网络。

ZTimer 的标准服务名为 `ztimer`。启动时在同一事务中归并本库的旧 `xtimer` 事件、忽略规则、告警规则及历史。旧上报和按服务筛选仍可用，调试规则按请求客户端的服务名返回。SDK 磁盘缓存按原服务标识隔离，更名之前需先补传完旧目录。该升级不会访问业务项目或业务数据库。

### 错误聚类

从「日志管理 → 错误聚类」进入。聚类使用当前项目、时间范围和服务，独立于日志关键词与等级筛选。统计 ERROR 日志、执行失败、业务失败及降级事件，过滤 SDK 自动生成的重复完成日志。显式记录的错误日志和调用失败是两条不同的观测记录，次数按事件计算，不代表请求数。影响用户只统计有明确 ID 的不同用户。

- 分组依据包括服务、事件种类、错误类型、错误码、调用位置和归一化后的消息。动态编号、UUID、部分时间戳等会替换为占位符。SDK 对 ERROR 日志记录文件名与行号。调用可显式填写简短的 Outcome.Reason，SDK 不主动把任意 err.Error() 原文写入日志。
- 每组显示首次和最近时间、12 段趋势和不同 Trace 的代表样本。点击组查看样本，进入现场后可以返回原组。没有 Trace ID 的错误仍计入分组。每页 100 组，查询上限为最近 100,000 条异常候选。模板可能合并相似消息或因行号变化而拆分，排查时请核对样本。

### 异常现场与导出

从代表样本进入「查看现场」，或在「Agent 调试」的单条链路中点击「查看完整现场」。现场始终按项目和 Trace ID 读取整个保留期的已上报记录，包含后到的批次。不同请求要使用不同的 Trace ID。

- 调用 `Init` 时默认启用异常上下文暂存。INFO 下，`Start` 或 `StartOutcome` 作用域里的 DEBUG 和输入、步骤、输出快照暂存在本进程，常规 INFO 立即入队。异常、降级、重试、零召回及显式 Retain 等触发保留。正常结束时舍弃临时 DEBUG。显式全量 DEBUG 和动态 DEBUG 仍按原规则工作。开启后作用域内的 DebugEnabled 可能返回 true，会增加快照构造开销。可用 `WATCHTOWER_INCIDENTS=off` 关闭默认暂存，已单独启用的 Sampling 仍独立生效。直接用 `New` 创建客户端时设置 `Config.IncidentDebug = true`，调用 `c.Start` 或 `c.StartOutcome`，再把返回的 `ctx` 传给 `wt.FromContext` 和 `wt.RecordRAG` 等函数。
- 务必在所有子任务完成后结束根调用。SDK 记录本地范围内预期接收条数，区分输入、步骤、输出、普通日志暂存超限和无效快照。视图提示未收到或已过期的记录、缺失的父节点和展示截断。旧版 SDK 或缺少根调用时可能显示完整性未知。已核对只覆盖 SDK 实际观测的本地范围，未埋点数据和进程突停前未上报的数据无法还原。
- 服务端按错误组保留最近的不同 Trace。环境变量 `WT_INCIDENT_SAMPLES` 默认 5，可取 1–20，`WT_INCIDENT_DAYS` 默认 30，可取 1–365。每小时按事件时间更新保留引用，同一 Trace 入选任何一组都会受到保护。只为异常临时收集的 DEBUG 有一天的迟到宽限，之后按现场策略清理。普通日志和原有快照默认保留 30 天，入选样本可延长，缩短现场保留期不会提前删除普通日志。旧数据可直接聚类，额外保留引用从升级后接收到的异常开始建立。
- 「导出脱敏现场」按事件时间和入库 ID 顺序输出 JSON，包含 rows 和 report。下载不受页面 1000 条或 8 MiB 展示上限影响。下载时再次检查常见凭据、用户及会话标识、电话、邮箱、简历和提示词等字段，保留结构化 ID 以便顺着链路排查。自由文本无法保证完全脱敏，外发前请检查文件，尤其是自定义字段、资源标识和快照正文。

### 双 Trace 对比

进入「Agent 调试」，先在列表点「设为基准」，再选择另一条的「与基准对比」。也可以直接点「对比 Trace」填写同一项目中的两个 ID。在单条链路中会预填当前 ID。可交换 A / B，查看变化方向。

- 比较整个保留期内已展示的记录，两侧都显示完整性信息。按服务、节点类型、调用名称、父路径及同名节点的开始顺序对齐，节点变化展示 B 减 A。同名并发节点的实际业务顺序可能不同。调用跨度取最早开始到最晚结束，跨机器时钟误差可能影响结果。
- 可以比较节点新增、移除、耗时、状态、重试、降级、业务结果，按模型对比输入输出 Token。快照按阶段、步骤名与出现顺序匹配，递归列出前 500 项 JSON 变化。RAG 按同一路径和方法下的文档 ID 匹配，展示顺位、各路排名、分数和采用变化。大整数 ID 应上报为字符串。

### 调用状态与业务结果

被调、主调支持按执行状态和业务结果筛选、分组。Agent 调试可筛选包含指定状态的 Trace，打开后仍看完整链路。会话和链路列表标出错误、降级和业务失败。调用统计、错误码忽略规则仍以技术结果为准，业务结果单独统计，未填写时不推断。失败、降级、重试或业务失败会触发本进程尾部采样保留。

```go
ctx, finish := wt.StartOutcome(ctx, "function", "Worker")
finish(wt.Outcome{Status: wt.Degraded, Business: wt.Failure, Reason: "callback_rejected"})
```

执行状态可用 `wt.Success`、`wt.Failure`、`wt.Degraded`、`wt.Retry`、`wt.Skipped`、`wt.Cancelled`、`wt.Timeout`。业务结果可填成功、失败、跳过。传入非空 Err 时优先识别超时、取消和普通错误。已处理的降级只填写状态和简短原因，避免传入原始响应。原有 Start 调用无需改写。SDK HTTP 包装会记录 HTTP 状态码，状态码本身不代表业务结果。

### 检索决策

「AI 分析 → RAG 检索」支持每个出题方向上报一次决策。旧的单路检索可继续不填 Decision。检索方式应分开命名，避免同一方向的自动埋点和汇总事件重复计数。渠道失败或降级率按该渠道实际参与次数计算，重排降级率只看参与重排的方向。原题采用率和 LLM 兜底率以有决策且参与检索的方向为分母。共同召回的原题会分别计入各渠道贡献率。

```go
_ = wt.RecordRAG(ctx, "question-plan", wt.Retrieval{
    Millis: 136,
    Candidates: []wt.Candidate{{ID: "demo-1", BM25: 1, Selected: true}},
    Decision: &wt.Decision{
        Source: "document", AfterDedup: 1, SelectedBy: []string{"BM25"},
        Routes: []wt.Route{
            {Name: "Milvus", Status: wt.Failure, Reason: "unavailable", Millis: 10},
            {Name: "BM25", Status: wt.Success, Hits: 1, Millis: 6},
        },
        Rerank: &wt.Route{Name: "cross", Status: wt.Timeout, Reason: "original_order", Millis: 120},
    },
})
```

选用原题填 `document`，指定唯一采用文档与贡献渠道。检索后交给模型填 `fallback`，填写检索渠道和回退原因。按题型直接跳过填 `bypass`，省略渠道、重排和候选，不触发零命中告警。

### 任务执行

打开「业务监控 → 任务执行」，按任务 ID 和计划时间查找一次执行。阶段时间为 Unix 毫秒，Occurred 为零时使用 SDK 当前时间。相同执行尝试共用一个 Attempt，多次收到同一尝试的开始记录只计一次。回调、写回等耗时用各自实测的 time.Duration 上报，最终业务结果来自 finished 事件。

```go
p := wt.TaskPoint{Scheduled: scheduledAt.UnixMilli(), GraceMillis: 60000}
_ = wt.RecordTask(ctx, "demo-task", "planned", p, 0, wt.Outcome{})
// 以下调用分别放到相应阶段。示例中的时长和 ID 均为本地模拟值。
p.Attempt = "attempt-a"
_ = wt.RecordTask(ctx, "demo-task", "queued", p, 0, wt.Outcome{})
_ = wt.RecordTask(ctx, "demo-task", "started", p, 0, wt.Outcome{})
_ = wt.RecordTask(ctx, "demo-task", "callback", p, 120*time.Millisecond, wt.Outcome{Err: wt.Code("503"), HTTPStatus: 503})
_ = wt.RecordTask(ctx, "demo-task", "writeback", p, 7*time.Millisecond, wt.Outcome{})
_ = wt.RecordTask(ctx, "demo-task", "finished", p, 0, wt.Outcome{Business: wt.Failure})
```

还可上报 migrated、scanned 和 skipped。只有 planned 指定了宽限期且到期后仍未看到开始、跳过或后续执行证据时，才会标记疑似漏执行。采集缺失也可能导致此标记。重复执行依据不同 Attempt 的开始记录判断，耗时汇总展示第一次执行。最多返回 500 次计划、5000 个阶段，超限丢弃边界的不完整分组。采集保留期仍按事件上报时间计算。

### 用户等待

「AI 分析 → 用户等待」按会话、轮次查看。每次提交只汇总一次，建议在收到首次显示回执或等待结束后上报。服务端的 ModelStart、FirstToken 和 FirstPush 均为从收到回答起算的毫秒偏移。浏览器用自己的单调时钟计算 Visible，不与服务端时间戳相减。Thinking 单列。没有浏览器回执时使用 pushed，Visible 留空，不计入用户等待均值和 P95。中断结果支持 quit、disconnected、timeout、error。

```go
ctx = wt.Session(ctx, "demo", 1)
_ = wt.RecordWait(ctx, "visible", wt.Wait{
    ModelStart: wt.Millis(20), FirstToken: wt.Millis(110), FirstPush: wt.Millis(125),
    Visible: wt.Millis(150), Thinking: wt.Millis(25000),
})
```

可选的 `sdk/browser/wait.mjs` 在提交时调用 `beginWait(onVisible)`。首段内容提交到 DOM 后调用返回对象的 `rendered()`，在连续两次动画帧回调之间留出一次绘制机会，得到首屏显示耗时估计。页面隐藏或调用 `cancel()` 会停止本次测量。工具仅回调毫秒数，业务侧负责将回执与轮次关联。它不会自行联网。

## 接入前检查

本仓库的独立测试不会启动、扫描或修改其他业务项目。下列内容供确认接入范围后使用。

1. 先在 WSL 验证望塔本地服务可用，确认 `GET /api/services?project=ZTimer` 返回 `ztimer`，InterviewAgent 的检索标识为 `InterviewAgent/rag`。默认地址为 `http://127.0.0.1:8787`，若调用端在独立容器中，容器内回环地址指向容器自身。
2. 在拟接入的进程核对 SDK 版本、项目名、服务名和 `WATCHTOWER_URL`。首次验证建议使用 INFO 和模拟标识。需要调用树与 RAG 分析时不要开启 `WATCHTOWER_LOGS_ONLY=1`。日志级别 OFF 只关闭日志上报，完全停止 SDK 网络上报应将 `WATCHTOWER_URL` 设为 `off`。
3. 每次请求建立独立根调用，传递返回的 ctx。准备一次正常检索和一次模拟降级，使用相同节点名及不同 Trace ID。只记录安全的文档 ID、分数和计数。涉及错误时正确结束调用，进程退出前调用 `Init` 返回的关闭函数。直接创建的客户端调用 `c.Close()`。关闭时每 2 秒核对一次尚未发完的字节数，队列无进展时停止等待，有进展时最多等待 10 秒。超时会打印剩余字节数，这时退出进程可能丢失尚未发出或落盘的记录。
4. 先看运行监控的采集诊断，再核对错误分组、异常前的快照、调用树和双链路差异。检查下载的 JSON 不含测试凭据。真实业务的上报覆盖率与端到端开销需在后续授权接入时单独验收。

## 独立测试

从 WSL 仓库根目录执行以下命令。无需业务项目、Milvus、外部模型或正在运行的望塔。

```bash
./scripts/test-standalone.sh
```

需要 Go 1.22+、Node 22.12+、npm、OpenSSL、Docker 和 MySQL 8.4 镜像。检测到 Windows 的 node.exe 时，浏览器测试使用 Windows Edge。纯 Linux 使用 Playwright Chromium，需要提前安装对应浏览器及运行库。

脚本运行竞态检测和 go vet，构建前端，随后启动临时 MySQL 容器和本地测试服务器。测试数据由仓库内的 SDK 和浏览器脚本生成。数据库使用独立的随机端口、随机口令和内存文件系统，脚本退出时停止并清理容器。测试不会运行 SDK 同步脚本或访问业务仓库。

- 百万条隔离测试使用 `WT_MYSQL_TMPFS=2g WT_MILLION=1 ./scripts/test-standalone.sh -run TestMillionLogs`，需留足 WSL 内存。测试直接生成 MySQL 样本，检查首尾页及排序。固定区间最多复用 64 份日志聚合结果，日志入库或定时清理会使缓存失效。深分页优先从近端查 ID，再取明细。
- 集成测试检查并发入库、记录唯一性、重试去重、时间边界、同毫秒分页、组合查询、无效请求和敏感字段处理。
- 重复验证异常链路与并发入库可用 `./scripts/test-standalone.sh -race -shuffle=on -count=3 -run 'Test(Incident|Scene|MySQLBurst)'`。暂存边界测试故意写入 260 个步骤，检查超出 256 条的 4 个步骤能否在完整性报告中准确标出。
- 断网补传可用 `WT_LOAD=1 go test ./sdk/log -run '^TestOfflineBurstReplay$' -count=1 -v`，在本地模拟接收端离线后恢复，核对已补传、待补传和丢弃条数。
- 浏览器测试检查错误聚类、文件下载与脱敏、双 Trace 对比、九个页面、项目切换、下钻、批量规则、空状态、自动刷新、检索方式、级别、关键词、详情、Trace ID、保存视图、错误码和自定义日期。
- 额外压测可运行 `WT_LOAD=1 go test ./sdk/log -run 'TestBurst|TestRequestLatency' -bench Disabled -benchmem -count=1 -v`。TestBurst 测单次日志调用，TestRequestLatency 测本地模拟处理函数（16 路并发、每组 8000 次请求、每请求 3 条日志）。接收端只读取数据，不写 MySQL。slog 对照只写 io.Discard。

## 日常运行

在仓库根目录运行 `./start.sh`，打开 [本地管理台](http://localhost:8787)。正常服务使用 Docker Compose 管理的 MySQL 8.4，端口 3318，凭据保存在 data/mysql.env。不要将这个文件提交到仓库。服务仅监听本机，未配置多用户登录。

默认查看最近 30 分钟，每 5 秒刷新。展开日志或翻页时自动暂停。自定义时间按浏览器时区解释，包含开始时刻，不含结束时刻。点击「跳到最近一条」定位符合当前过滤条件的最新记录。保存视图仅写入当前浏览器。

SDK 的普通队列默认 32768 条，错误优先队列 256 条。每批最多 256 条、约 1 MiB 原始数据，定时刷新间隔 200 毫秒。上报失败时重试一次。队列满或持续断网时可能丢失日志，可通过 Dropped() 查看丢弃数。消息过长时按 UTF-8 边界截断。常见凭据模式会被隐藏，业务侧仍应避免记录密钥和个人原文。

## 日志分析与上报边界

日志分布统计整个筛选区间的日志条数，不能用来推算请求数或成功率。悬停柱形图查看分段数量，点击级别或检索方式继续筛选。「同链路日志」保留时间范围，仅按 Trace ID 正序检索，返回可恢复之前的筛选和页码。翻页沿用首次查询的最大入库 ID，避免后续更大 ID 的补写记录挤动分页。它不能防止旧事务延迟提交或记录过期。手动刷新会回到第一页并更新上限。

SDK 的 Init 默认启用全部事件。设置 WATCHTOWER_LOGS_ONLY=1 或 Config.LogsOnly 可只发送日志。SDK 在本地输出和入队前检查常见凭据与带标签的简历字段，服务端再次检查。无法识别任意未标注的个人原文。过长的上下文字段会使该条记录被丢弃并计数，其他日志仍可上报。

## 断网缓存

设置 WATCHTOWER_SPOOL_DIR 或 Config.SpoolDir 启用。每个实例使用独占私有目录，重启后沿用原目录、上报地址、项目和服务。默认关闭，避免无意在业务主机保留数据。批次以脱敏后的 JSON 明文保存，文件权限 0600。Config.SpoolBytes 默认 64 MiB，最多 4096 批。达到上限丢弃新批次。不要把原始简历、令牌或敏感信息交给日志系统。

网络错误、408、429 或 5xx 重试后仍失败时落盘。每 200 毫秒最多补传一批，沿用 X-Batch，超过 23 小时的批次在处理时丢弃，服务端保留去重记录 24 小时。Pending() 为待补传条数，Dropped() 为已丢弃条数。进程突停前尚在内存的日志、队列满、磁盘不可写、超限和永久拒收仍可能导致丢失。用 `WT_LOAD=1 go test ./sdk/log -run TestOfflineBurstReplay -count=1 -v` 验证断网恢复。

[任务清单](TODO%20list.md)

## 高级查询与瀑布图

「日志管理 → 高级查询与导出」支持 AND、OR、NOT、IN、括号、正则匹配和字段比较。查询先与项目、时间及下拉筛选取交集。字符串用双引号包围，JSON 下标从 0 开始，duration 对应日志事件的 Value。正则先通过 Go 正则校验，实际匹配由 MySQL 执行。高级查询最多 2048 字节、128 个词法单元。日志正文支持关键词高亮，详情中可以复制单条、读取相同项目和服务前后各 50 条日志。上下文不限当前时间和筛选。导出包含当前页最多 80 条已脱敏记录。

```text
level = ERROR OR (agent = "Planner" AND payload.hits[0].score < 0.7)
user_id IN ("u1","u2") AND NOT message ~ "取消|重试"
```

「Agent 调试」瀑布图使用 SDK 记录的开始时间与耗时，旧事件用完成时间反推。自身耗时扣除父区间内直接子调用区间的并集。分布式时钟偏差、数据缺失和毫秒时间精度会影响结果。时间戳未同步时应结合节点自身耗时排查。

## 采样与埋点

默认不采样。Init 读取 WATCHTOWER_SAMPLE_PERCENT（0 到 100）和 WATCHTOWER_SLOW（如 3s）。直接创建客户端时可指定 Config.Sampling。以进程内最外层 Start 为边界，对 Trace ID 做稳定采样，务必结束每个 Span。采样启用后会为该作用域临时收集 DEBUG 上下文，增加 CPU 和内存消耗。失败、超时、慢请求、RAG 零命中、匹配动态 DEBUG 或主动调用 Retain(ctx) 会保留详情。ERROR 直接上报，调用、指标和分析事件独立计数。单链路最多暂存 256 条、512 KiB，单客户端最多 16 MiB。超限计入 Dropped()，正常策略过滤计入 SampledOut()。本地输出等级仍独立。跨服务只传递父子身份，各进程自行决定是否保留。

核心 SDK 使用标准库。入站使用 wt.HTTP(handler)，出站使用 &http.Client{Transport: wt.Transport{Base: http.DefaultTransport}}。HTTP 耗时到收到响应头。使用 wt.SQL{DB: db, Resource: "mysql"} 的 ExecContext、QueryContext 自动计时，不采集 SQL 原文。其他组件可用泛型 Observe 包裹操作。应用可周期调用 wt.ReportRuntime(instance, db) 上报 Go、连接池及 SDK 队列、丢弃、磁盘积压和已完成补传的成功率。

可选模块 sdk/adapters 单独构建（Go 1.23+，在模块目录使用 GOWORK=off）。支持 go-redis AddHook(adapters.Redis{Resource:"cache"})、gRPC 一元 UnaryClient / UnaryServer 拦截器、通过一元 gRPC 捕获 Milvus SearchResults 和 Eino 回调 adapters.Eino(prices)。仅在选用这些适配器时引入对应依赖。Eino 从回调读取用量和流式首个非空文本时间，不记录原始提示词。Milvus 仅记录文档标识、顺序和分数，使用前应确认 ID 可安全上报。多向量批次当前按返回顺序展示。埋点需要显式安装，不自动修改任何业务项目。

## AI 分析与运行监控

每轮使用同一个会话 ID 和不同轮次，在 Start 之前设置。回放只展示显式上报且仍保留的内容。模型单价单位为人民币 / 百万 Token，时长均为毫秒。零价格用于未提供价格的情况，面板为估算值。RAG 的零命中按实际参与检索且候选列表为空计算，主动跳过的方向不参与统计。若使用自动适配器，请避免重复手动上报同一次调用。

```go
ctx = wt.Session(ctx, "demo-session", 1)
ctx, end := wt.Start(ctx, "agent", "Planner")
defer end(nil)
_ = wt.RecordRAG(ctx, "hybrid", wt.Retrieval{Millis: 12, Candidates: []wt.Candidate{
    {ID: "doc-1", BM25: 3, Vector: 1, Fused: 1, Score: 0.95, Selected: true},
}})
_ = wt.RecordLLM(ctx, wt.Usage{Model: "demo", Input: 1000, Output: 200,
    Millis: 1200, TTFT: 150, ContextLimit: 8192, InputPrice: 2, OutputPrice: 4})
```

会话按 Session、轮次、Trace 汇总最近 500 组，模型和 RAG 各最多 5000 条，运行监控最多 20000 个样本，详情查询另有 16 MiB 正文与 JSON 上限，达到限制时提示缩小范围。选择 WatchTower 查看每 5 秒采集的自身资源、入库与接收速率、数据库估算空间、连接池和延迟。读写 P99 采用各自最近 1024 次操作。数据库容量来自 MySQL 元数据，可能滞后。

## 告警管理

规则与状态持久化在 MySQL。默认每 15 秒检查过去 1–60 分钟的窗口，严格大于阈值时触发。导航栏显示未静默告警数，站内保留 30 天变更历史，显示最近 100 条。没有配置任何对外通知。静默 30 分钟期间暂停状态切换，可手动解除。无有效指标数据不自动恢复。CPU 和内存使用窗口内已有样本的最低值，关键词、失败、零命中按次数，SDK 丢弃使用每实例窗口极差之和。错误率和 P99 按未忽略且未跳过或取消的入口调用计算。告警窗口独立于页面上的时间选择器。

心跳中断和监控点无数据规则在新建后等待一个完整窗口。按上报事件时间精确匹配服务和名称，下一次评估看到窗口内的新样本即恢复。无数据规则留空名称时监测整个服务的非心跳事件。心跳规则默认名称为 `sdk`，可用 `WATCHTOWER_HEARTBEAT=15s` 或 Config.HeartbeatInterval 开启，间隔至少一秒，默认关闭。另在调度循环实际推进时调用 `wt.Heartbeat("scheduler")` 并单独配置该名称。仅日志模式不会发送心跳。业务失败和降级告警按调用事件计数，排除重复的完成日志。

持续写入验证可执行 `WT_ROLLING=1 ./scripts/test-standalone.sh -run TestRollingQueries`。1 路和 4 路各以每 50 毫秒 64 个事件为目标，每组各做 100 次滚动日志查询和高基数调用分组，核对窗口移出、排序、总量、分组和写入唯一性。延迟包含本机 HTTP 处理、查询与结果编码，不含网络传输，实测依赖机器和负载。

完整隔离验证可执行 `WT_ROLLING=1 WT_ADAPTERS=1 WT_MYSQL_TMPFS=2g WT_MILLION=1 ./scripts/test-standalone.sh`。适配器测试使用本地模拟回调和传输，不连接业务服务。
