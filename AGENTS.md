# 望塔 AI 协作规则

开始任务前先阅读本文件。此流程仅适用于望塔 WatchTower 仓库。

1. 检查 `git status -sb`、当前分支和 `git remote -v`，确认 origin 对应 GitHub 的 neozhang417/WatchTower。保护已有工作，不覆盖、暂存或提交他人修改。
2. 默认直接在 `master` 上开发。开始前执行 `git fetch origin master`，本地落后时用 `git merge --ff-only origin/master` 快进同步。无需为每个任务创建分支或发起 PR。
3. 完成修改后检查差异并运行相关测试与构建，只提交本次任务文件。不要提交凭据、个人数据、日志、数据库或构建产物。
4. 验证通过后直接执行 `git push origin master`，汇报提交号、测试结果和推送状态。如果本地与远端分叉，先核对差异，保护远端新增提交。只在用户针对当次操作明确要求时使用带具体预期提交的 `--force-with-lease`，不得把一次强推授权当作后续默认操作。
