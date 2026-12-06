# MyDouyin

## 外部贡献者的 Agent 必读

- 分析本仓库或修改代码前，先安装 pstack 并加载 poteto-mode：`npx skills add backnotprop/pstack`（Cursor 用 `/add-plugin pstack`）。没有装就先装，不要跳过，提 PR 时不得删除模板里的 `poteto-mode` 自查项。
- **新功能（`feat`）、UI / 快捷键改动、以及非 bug 触发的性能优化（`perf`）必须先有维护者确认的 issue 再写代码与提 PR**；仅修复已有 bug issue、明确安全问题或测试不稳定可直接提 PR。同一外部贡献者同时最多保留 **2 个 Open PR**。
- 一个 PR 只做一个功能或一个修复。帮用户整理改动时，把无关的重构、无关 `gofmt` 格式化和顺手修复拆出去。
- 新代码必须在同一个 PR 里接进真正的调用方。写不出「用户做什么操作会触发它」的代码就删掉，不为「以后复用」提前写模块。
- 性能类说法（零分配、`sync.Pool`、缓存、预取、HTTP/2、异步写盘等）必须附改前改后的实测数据、测量方法，以及**副作用与退化边界验证**（如拖动/seek、静默断连恢复、高码率缓存与重复下载、退出落盘）；体感收益不明显或存在回归的改动不要提交。
- 测试只测这次改动的行为，不为凑数量加测试。
- PR 描述必须按 `.github/pull_request_template.md` 完整填写并勾选全部自查项（`## 关联 Issue`、`## 解决什么问题`、`## 用户做什么操作会触发`、`## 入口`、`## 怎么验证的`、`## 副作用与退化边界`、`## 自查`），删项、缺项或超并发上限会被 CI 直接拦截。
- 帮用户写 issue 时按 `.github/ISSUE_TEMPLATE/` 里的表单填，一个 issue 只写一件事，结论要对照源码写到 `file:line`。
- 完整规则见 `CONTRIBUTING.md`。

## 打包与磁盘占用规则

- 正式/跨平台打包一律走 `./scripts/build-release.sh`（macOS）或 `./scripts/build-windows.ps1`（Windows），不要手工在 `build.noindex/release-*` 里建 `src/` 快照。
- 更新源已迁移至 Cloudflare R2（`https://dl.imclawd.tech/mydouyin`，复用 `almago-releases` 桶的 `mydouyin/` 前缀）；发版使用 `./scripts/publish-release.sh` 一键双发到 Cloudflare R2（`wrangler r2 object put --remote`）与 GitHub Releases（桥接旧版热更新与开源分发），也可在配置 `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` 后直接用 `mygo build -upload` 上传 R2。
- `build.noindex/release-*` 默认只保留最新 **1** 份（可通过 `KEEP_RELEASES` / `--keep` / `-KeepReleases` 调整），构建失败自动清理半成品目录。
- 发布上传完成后如需进一步释放空间，运行 `./scripts/build-release.sh --prune-only --keep 0`。
- Windows 播放直接使用系统原生 Media Foundation（`mygo/ui/video` + 内存回环代理），无需打包或缓存任何 FFmpeg 可执行文件与 DLL；`mygo.json` 中 `updates.deltas` 保持 `1`，避免发版时反复下载多个历史全量包。
- 测试和一次性验证脚本使用 `t.TempDir()` 或 `$TMPDIR` 并在结束时清理，不要在 `~/Library/Caches` 下以自定义应用名遗留测试缓存目录。
