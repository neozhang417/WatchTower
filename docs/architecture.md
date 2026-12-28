# 望塔开发指南

望塔保持单进程部署，Go SDK 独立成模块。浏览器和 SDK 都沿用原有 API。启动时读取一次配置，连接 MySQL，执行建表与升级，创建服务和路由。监听成功后启动后台任务。收到 SIGINT 或 SIGTERM 后停止接收新请求，等待后台任务退出，最后关闭连接池。

## 后端

| 目录（相对 server） | 负责的工作 |
| --- | --- |
| `cmd/watchtower` | 进程入口和退出信号 |
| `internal/bootstrap` | 装配依赖、启动与停止 HTTP 服务 |
| `internal/config` | 默认值、环境变量解析、范围校验、项目及服务名 |
| `internal/router`、`internal/middleware` | 装配路由、静态资源、本机访问和请求来源检查 |
| `internal/handler` | 在 `API.Bind` 注册端点，解析请求，映射 HTTP 状态，处理流式下载 |
| `internal/service` | 批次校验、查询聚合、异常现场、告警、动态调试授权和诊断 |
| `internal/model`、`internal/dto` | 领域数据和计算、请求及查询快照类型 |
| `internal/repository` | 事件和告警存储接口、流式读取接口 |
| `internal/dao` | 实现仓储接口，负责 GORM 读写、快照、分页、批次事务和查询缓存 |
| `internal/entity` | 七张表的持久化结构、表名与列映射 |
| `internal/infrastructure`、`internal/migrations` | 打开连接池和执行幂等升级 |
| `internal/worker`、`internal/collector` | 定时调度、当前进程与 WSL 资源采集、日志解析 |
| `tests` | 临时数据库集成测试、浏览器验证和负载测试 |

HTTP 处理函数依赖服务，服务依赖仓储接口。业务代码不读取进程环境变量。配置、数据库、统计缓存、告警锁和临时规则按实例创建。测试夹具仅供串行的数据库用例共用，各用例会清理临时库。不要将这些共享表测试标为并行。

### GORM 与 SQL 参数绑定

服务使用 GORM v1.31.2 和 gorm.io/driver/mysql v1.6.0。启动时将 MySQL 连接池交给 GORM，再通过 GORM 执行显式迁移，不启用 AutoMigrate。新增字段时检查 `migrations/schema.go` 和对应的 `entity`。事件读写转换集中在 `dao/event.go`，持久化结构与 SDK、领域对象、API 响应分开维护。

- 规则、告警、告警历史、批次令牌及文件偏移使用 GORM 模型。告警恢复时用明确的更新字段写回 false、0 和 NULL。
- 日志写入用 `CreateInBatches`，每批最多 256 条。去重令牌、全部事件、异常样本引用和文件偏移在同一事务内提交。重复令牌跳过写入，任一步出错时整笔回滚。
- 聚合、窗口函数和快照查询可以写成多行 SQL 常量，通过 `db.Raw` 或 `db.Exec` 绑定参数执行，示例见 `dao/retention.go`。流式读取事件时用 `Rows` 和 `ScanRows` 按列名映射。
- 普通条件用 `Where("project = ?", project)`。表名、字段名、运算符和排序方向由代码固定或从允许列表映射。不要将输入直接传给 Order、Select、Table、Joins 或 Expr。高级检索先解析有限语法，再将 JSON 路径、正则和普通值单独绑定。参考 [GORM 官方安全指南](https://gorm.io/docs/security.html)。
- 驱动关闭多语句与客户端参数插值。GORM 不输出带业务数据的 SQL。新增筛选项时同步覆盖引号、反斜杠、问号、中文、非法字段与排序方向，测试见 `server/tests/gorm_test.go`。

### 增加查询条件

1. 在 `service/query.go` 判断参数含义。需要增加公共参数时更新 `dto.Search`。在 `dao/query.go` 添加过滤条件。列名用白名单，值用参数绑定。
2. 时间范围使用左闭右开区间。总数、最新时间与当前页共用一次读事务。摘要缓存键会从参数副本中去掉页码、排序、快照编号和分组，快照编号单独参与匹配。
3. 新的统计计算放入 model 或 service。参考 `service/query_test.go`，使用内存数据验证空结果、忽略规则和统计口径，再在 `tests` 验证 SQL 与跨页一致性。
4. 在对应前端功能目录接入参数，补上浏览器场景。涉及用户保存的视图时，保留旧值读取逻辑。

### 增加事件或后台任务

- 新事件同时核对 SDK 字段、脱敏、服务端白名单和存储映射。批次标识、事件、异常引用、可选文件偏移共用一次写事务。服务端去重窗口与 SDK 补传时限相互依赖。
- 数据表变更需兼容存量数据。当前批量写入显式指定列，事件读取依赖列序，改表前同步核对 `ingest.go`、`store.go`、迁移和测试数据生成器。
- 周期任务在 `worker.Run` 注册，间隔从 config 读取。单次工作由服务或采集器执行。先完成当前轮再等待下一轮，同一任务不会重叠执行。

## 前端

`web/src/main.tsx` 加载公开设置并挂载 React。`app/App.tsx` 组合页面，`app/navigation.ts` 保存标签与视图定义，`app/useWorkspace.ts` 负责项目、筛选、时间窗口、分页快照、请求取消和历史导航。UI 沿用原有表格与筛选交互。

| 功能目录 | 组件 |
| --- | --- |
| `features/monitoring` | 筛选、指标、分组、趋势、明细表 |
| `features/logs` | 日志摘要、高级查询、上下文和错误聚类 |
| `features/traces` | 调试授权、调用树、瀑布图、双 Trace 对比 |
| `features/analysis` | RAG、模型、会话、任务、运行时与诊断 |
| `features/alerts` | 告警规则、历史和轮询 |
| `shared`、`styles` | 共享类型、格式化、快照和状态组件、样式入口 |

## 验证

在 WSL 的仓库根目录运行。完整测试会启动临时 MySQL 8.4，保持独立端口与数据目录。单独执行 Go 单元测试会跳过需要临时库的用例。

```bash
go test -race ./server/... ./sdk/...
WT_ADAPTERS=1 WT_ROLLING=1 WT_MYSQL_TMPFS=2g WT_MILLION=1 ./scripts/test-standalone.sh
WT_LOAD=1 go test ./sdk/log -run 'TestBurst|TestRequestLatency|TestOfflineBurstReplay' -bench . -benchmem -count=1 -v
```

SDK 压测的 HTTP 接收端仅解码，不写 MySQL。未开启磁盘缓存的离线用例预期丢弃，开启缓存后的补传用例要求待发送和丢弃计数都为零。数据库实测使用 TestMySQLBurst、TestRollingQueries 与 TestMillionLogs。
