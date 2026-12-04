<!-- wd2law:begin -->
## wd2law 项目管理
- 项目状态在 `.wd2law/`，只通过 `wd2law` CLI 修改，不要整体读取；开始或继续工作先运行 `wd2law context`。
- 在 session 中做任务：`wd2law session start <任务>`；暂停或上下文很长时 `wd2law session checkpoint -m "进展" --next "下一步"`。
- 任务完成用 `wd2law done` 并按其输出清理；换设备交接用 `wd2law save`。命令详见 `wd2law` skill。

### 项目规则
- 参数和输出格式是契约，修改需要决策记录（`wd2law decide`）。
- 错误输出到 stderr 并返回非零退出码；stdout 保持可被程序解析。
- `--help` 保持准确；完成前运行 `go test ./...`。
- 约定：build `go build ./...`；test `go test ./...`
<!-- wd2law:end -->
