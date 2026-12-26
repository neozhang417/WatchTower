# 望塔 Watchtower

面向 WSL 本地开发的 Go 监控台。后端和前端共享一个地址，MySQL 8.4 由 Docker Compose 管理。进度见 [任务清单](TODO%20list.md)。

## 启动与访问

在 Ubuntu 的仓库目录执行 `./start.sh`，打开 [管理台](http://localhost:8787)。需要 Go 1.22+、Node 22.12+、npm、OpenSSL、Docker Compose 和可用的 Docker 引擎。首次运行生成本地凭据。后端只监听回环地址，未配置多用户登录，请勿开放到局域网或公网。

- `./db.sh` 单独启动数据库。端口为 127.0.0.1:3318，持久数据卷为 watchtower_db。请妥善保管 data/mysql.env，不要提交。
- 前台运行时按 Ctrl+C 停止后端。停止 MySQL 可运行 `docker compose --env-file data/mysql.env stop mysql`。
- 页面默认展示最近半小时，每 5 秒刷新。翻页或展开日志时暂停。自定义窗口为左闭右开，时间使用浏览器时区。ZTimer 的已导入历史日志可选 2026-12-06 16:48 至 23:40（北京时间）。没有新的请求时不会生成演示数据。
- 点击失败量、选择错误码、打开关联日志。点击返回恢复视图。忽略规则以项目、服务、操作、错误码为范围，作用于查询，不删除数据。保存的监控项在当前浏览器存储，忽略规则在数据库存储。
- 调用量来自完成事件，长连接会在结束后记一条。成功率和失败率的分母为成功量加失败量，忽略量单列。P95、P99 由未忽略样本排序计算。分组表最多显示 200 组。长时间窗和高基数查询会增加内存占用。
- 每 5 秒读取 Linux 进程和 WSL 总负载。进程使用 RSS，单核满载为 100%。主机内存用总量减去可用量，CPU 按所有逻辑核归一化。没有运行的服务不显示进程数据。

## 接入

`sdk/log` 为 Go 1.19 兼容的独立 SDK。仅 InterviewAgent 后端与 ZTimer 定时服务使用 `watchtower.local/sdk` 和本地 replace。修改 SDK 后执行 `./sync-sdk.sh`，将源码同步到同级 InterviewAgent 与 ZTimer 的 xtimer 模块的 third_party/watchtower，再重新构建服务。发布路径尚未确定。

```go
import wt "watchtower.local/sdk/log"

// main 内初始化一次
defer wt.Init("InterviewAgent", "backend")()

// 在业务函数中复用传入的 ctx
f := wt.Get(ctx)
f.User = userID
ctx = wt.With(ctx, f)
ctx, finish := wt.Start(ctx, "function", "Evaluate")
defer func() { finish(err) }() // err 为命名返回值
wt.FromContext(ctx).Debugf("已处理 %d 道题", count)
```

| 环境变量 | 默认值 | 用途 |
|---|---|---|
| WATCHTOWER_URL | http://127.0.0.1:8787 | 接收地址，off 停止远端入队 |
| WATCHTOWER_LEVEL | INFO | SDK 上报等级，可设 DEBUG、INFO、WARN、ERROR、OFF |
| WATCHTOWER_LOCAL_LEVEL | OFF | SDK 本地 stderr 等级，独立于原项目日志配置 |

- 目前覆盖 HTTP、Kratos gRPC 入口、已接入的 Agent 及业务函数、模型调用、Redis、部分 MySQL 操作和任务回调。未埋点的函数不会自动出现。已支持部分 HTTP 上下文传递，尚未覆盖所有跨进程链路。
- 兼容导入 /tmp/interview-backend.log、/tmp/interview-frontend.log 和 ~/ZTimer/logs/xtimer.log。网关与用户服务不采集、不展示，之前已入库的数据按原保留期自动过期。每两秒检查新增内容。无时间戳的行沿用上一条时间，首条使用文件修改时间。按 30 天滚动保留。SDK 只采集新写入的埋点，历史文本不会反推调用次数。
- 常见密码、令牌和连接串匹配后隐藏整行，业务侧仍应避免记录简历、密钥和请求正文。平台默认只供当前本地环境使用。
- SDK 默认普通队列 32768 项，错误优先队列 256 项，另设字节限制。每批至多 256 条或等待 200 毫秒。发送失败重试一次，连续失败短暂降级。超载或断网可能丢失，Dropped() 可读取丢弃数，退出最多等两秒。无磁盘补传。
- 两个项目同时启动前注意 MinIO 和 xtimer 都使用主机 9001 端口。当前未修改任何业务端口。

## 验证

```bash
go test -race ./sdk/... ./server/...
go vet ./sdk/... ./server/...
WT_LOAD=1 go test ./sdk/log -run TestBurst -bench . -benchmem -count=1 -v
WT_INTEGRATION=1 go test ./server -run TestMySQLBurst -count=1 -v
(cd web && npm run build)
```

MySQL 压测使用临时表。SDK 的生产端吞吐测试与数据库端到端测试口径不同。web/check.cjs 用于此次本地验收，依赖 Playwright 和本次测试时间窗内的记录。
