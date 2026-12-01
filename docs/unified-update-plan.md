# video_cut 更新机制改造方案

日期：2026-12-01。状态：已实施；本文保留评审时的设计，运行与发布约定见 [统一更新机制](update-mechanism.md)。源码基线：`4b5742b`。

工作区总方案：[四项目统一更新方案](../../docs/unified-update-plan.md)。本文件保留本仓独立可读的改造范围；未来公共协议文档随核心版本同步进各仓。

## 1. 本仓目标

统一更新中心只管理 `app`，替换原 exe / 整个 `.app`。FFmpeg/ffprobe 默认从系统 PATH 探测并使用；找不到时提示安装并加入 PATH，或在设置中指定可执行文件，不提供下载和更新。

公共规则：GitHub/镜像用于检查和下载；异步检查、主动应用；签名清单和 SHA-256 必须通过；下载与应用分开；相关任务结束后替换；健康确认前保留旧版；配置、原视频及导出文件不进入替换范围。

## 2. 当前已有实现

| 源码 | 核对结果 |
| --- | --- |
| [updater.go](https://github.com/like-ycy/video_cut/blob/4b5742b7a77d7fa47cc7ebd8f92494bdfad44b0c/go/internal/updater/updater.go) | latest 检查和镜像下载；仅在 `expectedDigest != ""` 时验证摘要，因此 API 不带 digest 会跳过该步骤 |
| [apply_windows.go](https://github.com/like-ycy/video_cut/blob/4b5742b7a77d7fa47cc7ebd8f92494bdfad44b0c/go/internal/updater/apply_windows.go) / [apply_darwin.go](https://github.com/like-ycy/video_cut/blob/4b5742b7a77d7fa47cc7ebd8f92494bdfad44b0c/go/internal/updater/apply_darwin.go) | 后台脚本替换主程序并重新启动；需要升级为有健康确认和恢复日志的事务 |
| [app.go](../go/app.go) | `CheckUpdate`、`DownloadUpdate`、`ApplyUpdateAndRestart` 等 API；导出时拒绝应用主程序更新 |
| [UpdateModal.tsx](https://github.com/like-ycy/video_cut/blob/4b5742b7a77d7fa47cc7ebd8f92494bdfad44b0c/go/frontend/src/components/UpdateModal.tsx) | 已有下载、取消、安装弹窗和镜像选择，可复用交互基础 |
| [ffmpeg.go](../go/internal/ffmpeg/ffmpeg.go) | 使用 PATH 及系统常见目录定位 ffmpeg/ffprobe，需要补齐显式路径设置和统一缺失提示 |
| [config.env](../tools/config.env) / [release.yml](../.github/workflows/release.yml) | 纯 Go 模板，发布三平台主程序 zip 与 SHA256SUMS |

## 3. 改造内容

1. 同步四仓公共 `updatecore`，将现有 updater 的网络、版本判断和替换过程收敛到公共核心。本仓仅配置项目标识、精确包入口、组件定义和任务锁。
2. 主程序更新要求强制摘要验证，不能保留“没有 digest 也算验证完成”的分支；旧版入口通过过渡 Release 保持兼容。
3. 保留 `videocut_<ver>_<goos>_<goarch>.zip`，主程序更新只替换 exe / `.app`，不以整个安装目录覆盖。
4. 扩展媒体工具唯一解析入口：“显式可执行文件路径优先，否则探测 PATH”。配置失效时报错，清空恢复自动探测；提供文件选择和重新检测。所有新探测、代理视频和导出任务使用保存后的配置，已运行任务不中断。修改系统 PATH 后提示可能需重启应用。
5. 导出、代理生成、探测等在用资源统一登记；应用更新等待相关进程结束，并通过同一锁阻止新任务启动。Go 更新前还需保存当前可恢复的编辑状态；不因点击更新丢失剪辑点。
6. `UpdateModal` 接入统一更新中心和 DTO，区分下载完成、等待任务、待重启、已应用、恢复旧版。下载期间允许继续编辑，最终重启由用户触发。
7. 迁移完成后移除重复 updater 状态与路径推断，不保留一套界面更新逻辑和另一套安装逻辑。

## 4. 发布与迁移

- Go 继续按 `vX.Y.Z` 发版；FFmpeg/ffprobe 由用户自行安装和维护。
- 增加仅含 `app` 的非 latest 固定更新索引；版本资产不可覆盖，索引在公开资产验证后更新。
- FFmpeg 缺少当前操作需要的编解码能力时提示具体错误，不触发程序下载安装。
- 纯 Go 标准包保持原有布局，不新增媒体工具组件；现有 FFmpeg/ffprobe 文件不覆盖或删除。

## 5. 本仓验收

| 场景 | 结果 |
| --- | --- |
| Go 独立更新 | 可恢复编辑状态、设置、媒体及第三方工具不被覆盖 |
| 媒体工具检测与配置 | PATH 可用即使用；缺失有安装指引；手动路径优先，无效时报错，清空恢复自动探测 |
| 导出或代理生成中应用更新 | 任务不被强杀；等待结束，无新任务竞态 |
| GitHub API 缺 digest / 镜像提供错误包 | 必须取得可信摘要并验证，否则禁止安装 |
| 目标不可写、Windows 文件占用、替换中断 | 明确错误或恢复旧版，不丢失可运行程序 |
| 实际短片导出 | 检查输出文件可播放、音视频流与既有导出选项相符 |

覆盖 Windows amd64、macOS arm64/amd64。实现后的本地验证与需实机确认的项目见 [统一更新机制](update-mechanism.md)。
