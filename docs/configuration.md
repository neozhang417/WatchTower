# 运行配置

所有设置可选。默认运行 `./start.sh` 使用本地 Docker MySQL 8.4，前端和 Go 服务在 WSL 运行。服务启动时读取环境变量，修改后需要重启。时间使用 Go 时长格式，例如 `5s`、`15m` 和 `1h`，范围为 1 秒到 24 小时。超出范围或格式非法时启动失败。

```bash
WT_PORT=8788 WT_PAGE_SIZE=100 WT_REFRESH_INTERVAL=10s \
WT_EXTRA_PROJECTS='{"Demo":["api","worker"]}' ./start.sh
```

本例使用 `http://127.0.0.1:8788`。调用端同步设置 `WATCHTOWER_URL`。SDK 的 `WATCHTOWER_*` 环境变量仍在 [README](../README.md) 说明。

## 服务与数据库

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| WT_PORT | 8787 | HTTP 端口，1–65535。仅监听 127.0.0.1 |
| WT_WEB_DIR | web/dist | 静态资源目录，指向构建输出，避免暴露源码和配置 |
| WT_HEADER_TIMEOUT / WT_READ_TIMEOUT | 5s / 15s | 请求头与完整请求的读取超时。停机时 HTTP 请求排空也使用后者 |
| WT_EXTRA_PROJECTS | 无 | 追加项目与服务列表，不能覆盖内置项目。名称非空且不超过 48 字节，服务名不能重复或使用 WSL |
| WT_EXTERNAL_DB | 0 | 仅启动脚本读取。设为 1 跳过 Docker Compose，直接连接已准备好的望塔专用库 |
| WT_DB_HOST / WT_DB_PORT | 127.0.0.1 / 3318 | MySQL 地址与端口。Compose 的宿主端口也读取 WT_DB_PORT |
| WT_DB_USER / WT_DB_NAME | watchtower / watchtower | 已有数据库的用户和库名 |
| WT_DB_FILE | data/mysql.env | 凭据文件，读取 WT_DB_PASSWORD 一行。自备文件请限制访问权限并放在仓库外 |
| WT_DB_POOL | 16 | 最大连接数 1–256，空闲连接最多 8 个 |

内置的 db.sh 初始化固定库名、用户名和凭据文件。自备数据库请配合 `WT_EXTERNAL_DB=1` 使用，单独准备 MySQL 8.4 库和凭据。启动时会自动建表和升级，后台会清理过期数据，只能指向望塔专用库。改动端口不会更改已有卷的密码。

## 数据与查询

| 环境变量 | 默认值 | 用途及范围 |
| --- | --- | --- |
| WT_EVENT_DAYS / WT_ALARM_DAYS | 30 / 30 | 常规事件与告警历史保留天数，各 1–3650 |
| WT_INCIDENT_DAYS / WT_INCIDENT_SAMPLES | 30 / 5 | 异常样本保留 1–365 天，每组 1–20 条不同 Trace |
| WT_CLEANUP_INTERVAL | 1h | 启动时清理一次，之后按间隔运行。缩短保留期会删除过期记录 |
| WT_PAGE_SIZE | 80 | 事件明细每页 1–500 条，前端从查询响应获取 |
| WT_GROUP_LIMIT | 200 | 分组统计最多 1–2000 组 |
| WT_SUMMARY_CACHE | 64 | 每实例最多缓存 1–512 份日志聚合 |
| WT_TRACE_ROWS / WT_TRACE_MIB | 1000 / 8 | Trace 和现场预览最多 1–10000 条，正文与快照共 1–64 MiB。导出仍流式读取保留记录 |
| WT_INCIDENT_LIMIT | 100000 | 聚类候选上限 1–100000，截断时界面提示 |
| WT_ANALYSIS_ROWS | 5000 | LLM、RAG 和等待分析最多 1–50000 条。运行时、任务和会话保留原有独立上限 |
| WT_DEBUG_RULES | 128 | 临时 DEBUG 规则最多 1–1024 条 |

入选的异常样本可延长常规记录的保留期。异常专用 DEBUG 仍有一天宽限。缩短常规事件保留期前请核对样本策略。去重窗口、SDK 协议限制、脱敏规则和本机访问限制保持原值。

## 调度与显示

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| WT_SAMPLE_INTERVAL | 5s | 采集望塔进程和 WSL 主机资源 |
| WT_REFRESH_INTERVAL | 5s | 前端实时查询和动态 DEBUG 列表轮询 |
| WT_ALERT_INTERVAL | 15s | 后台评估告警和前端刷新告警 |
| WT_MUTE_DURATION | 30m | 单次静默时长 |

`GET /api/settings` 仅公开 refreshMs、alertMs、muteMs、incidentLimit。页面启动时读取，服务重启后刷新页面即可生效。旧版后端没有该接口时使用默认显示设置。
