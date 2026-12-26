# 望塔 Watchtower

WSL 本地单仓库。server 为 Go 服务，web 为 React 管理台，sdk 为独立 Go 模块。进度见 [任务清单](TODO%20list.md)。

在仓库根目录运行 `./start.sh`，浏览器打开 http://localhost:8787 。按 Ctrl+C 停止前台服务。需要 Go 1.22+、Node 22.12+ 和 npm。

当前项目列表由后端提供。页面未接入遥测时显示空状态。模块路径为本地占位，发布前需替换。
