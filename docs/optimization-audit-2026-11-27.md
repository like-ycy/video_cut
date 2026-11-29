# video_cut 多维优化探测

审查日期：2026-11-27（Asia/Shanghai）。基线：`a886304`，工作区初始无未提交修改。检查结构统一提交 `2bf7101`、后续打包修正及当前 `xwang-ui v0.6.0` 前端。以下是当前版本问题，不默认归因于最近的目录或 UI 调整。

覆盖打开/探测、预览代理、缩略图、导出与取消、失败恢复、更新包解压、构建发布和测试。仅交付文档；真实 FFmpeg 实验采用几秒钟的合成视频，未操作现有媒体文件，临时测试源码均已删除。

## 优先级与建议顺序

P1 为功能错误、静默丢失输出内容或路径边界问题；P2 为性能、恢复体验及工程可靠性改进。

| 编号 | 优先级 | 问题 | 证据状态 | 建议工作量 |
| --- | --- | --- | --- | --- |
| VC-01 | P1 | 代理文件成功生成仍可能不可播放，播放器失败没有升级转码路径 | 真实合成媒体复现、代码确认 | 中 |
| VC-02 | P1 | 精准 MP4 导出丢失字幕但无警告；混合导出缺少完整流约束 | 字幕实测、其余代码确认 | 中 |
| VC-03 | P1 | Go 更新解压回退可沿符号链接写出目标目录 | 临时压缩包复现 | 中 |
| VC-04 | P2 | FFmpeg 错误转换丢失原始原因，日志又无容量限制 | 错误对象复现、代码确认 | 小 |
| VC-05 | P2 | 预览/缩略图 CPU 与磁盘竞争，取消导出后缺少预览恢复 | 代码确认；设备收益待测 | 中 |
| VC-06 | P2 | 导出参数和成片验证不足，难以及时识别混合裁剪异常 | 代码确认；真实边界样本待测 | 中 |
| VC-07 | P2 | 本地与干净检出的测试能力不一致，发布断言与工具版本仍有边界 | 本地测试、Shell 复现、代码确认 | 小到中 |

先处理 VC-01/02/03，VC-04 可顺带完成；之后以小型固定媒体集推进 VC-06/07，再评估 VC-05 的具体性能方案。

## 复核意见（2026-11-29）

对照基线 `a886304` 逐条复核，并独立重跑了测试与合成媒体实验。总体判断：行号、复现描述和不变量判断基本都对得上，7 条里 6 条完全成立；VC-05 方向对但影响写重了，VC-06 有两条是潜在而非现存问题。另有 7 条审计漏掉的，见本节末表格。

已独立复现的三条：

- **VC-01**：自造 2 秒 160×90 MPEG-2/MKV，跑 `-c copy -movflags +faststart out.mp4`，退出码 0，`ffprobe` 读回仍是 `mpeg2video`。与文档结论一致。
- **VC-07**：本机 `go test ./...` 失败项正是 `TestResolveChecksPathAndReturnsBareNames` 与 `TestResolveReportsMissingCommandSeparately`（含 `only_ffmpeg`、`only_ffprobe` 两个子例），原因与文档描述一致；`go/tests` 下 6 个 smoke 用例因缺素材跳过；`git ls-files '*_test.go'` 输出 0 条。
- **打包断言**：`release.yml:87,90` 仍是 `echo "$names" | grep -q`，`tools/package.sh:84/135`、`93/144` 重复定义且两份内容逐字相同，`wails@latest` 仍在。

### VC-05 复核更正：影响写重了

`cancelPreviewTasks()` 只 cancel，不删代理文件；`clearProxyCache()` 仅在打开新视频时调用。因此常见路径（代理已生成 → 导出 → 取消）里 `media.current` 仍指向 `preview.mp4`，`thumb_*.jpg` 也仍在盘上，播放器与时间轴都不会坏。真正会坏的是窄场景：长片刚打开、代理还在整片 remux 时就点导出，`BuildProxy` 被取消并 `os.Remove(out)`，播放器退回不可播的原始文件且没有重试。原文「用户通常需要重新打开视频」应改为「仅当导出打断了仍在进行的代理/缩略图生成时需要重新打开」。资源竞争那条（15 路 seek、每进程线程数不限制、整片 remux 与抽帧并行）描述准确，无需修改。

### VC-06 复核更正：只有两条是现存问题

`app.go` 的 `if mode == "exact"` 意味着只有 UI 传 `"exact"` 才进精准分支，传其它值反而落到 fast，而 `export.Run` 会当 exact。不一致是真的，但当前 UI 只有两个取值，属潜在问题，不是现存缺陷。有用户价值的是另外两条，建议从「不变量不一致」里单独拆出：

- `duration := req.End - req.Start` 用的是**未钳位的 Start**；`fmtTS` 把 `-ss` 钳到 0 只影响时间戳，时长仍按负起点计算，负起点会导出超出所选范围的内容。
- `End-Start < 1` 拦不住 `NaN`（NaN 比较恒 false），`Start/End` 也没有非负与有限性校验。

### 复核新增发现

| 编号 | 归属 | 问题 | 依据 |
| --- | --- | --- | --- |
| 补-1 | VC-01 | `NeedsProxy` 完全不看音轨：H.264+AC3 的 MP4 被判「可直接播放」，根本不生成代理，WebView 里没声音或直接失败。比原来的 MPEG-2 例子更常见 | `video/probe.go:154`；`AudioCodecs` 只用于展示 |
| 补-2 | VC-01 | remux 路径 `-map 0:a?` + `-c copy` 会把不兼容音轨原样搬进 MP4：MKV(H.264+AC3) 属于「需要代理」，代理也生成了，出来仍是 AC3，等于白做 | `preview/media.go:175-179` |
| 补-3 | VC-01 | `primaryFormat` 取 `format_name` 第一段，`matroska,webm` → `matroska` → 真 webm 文件被误判不可播，白转一路代理（与原问题方向相反） | `video/probe.go:177-183`，`playableContainers` 无 webm 容器名 |
| 补-4 | VC-01 | `CanFastTrim` 恒为 `true`，前端从未读取，是可清理的死字段 | `video/probe.go:155`；前端仅 `types.ts` 有定义 |
| 补-5 | VC-04 | `readableError` 里 `strings.Contains(lower,"disk")` 会把 `/Volumes/Disk2/...` 这类路径误报成「磁盘空间不足」 | `export/export.go:452` |
| 补-6 | VC-02 | MKV 输出用 `-c:s copy`，源字幕是 `mov_text` 时 MKV 不支持，copy 失败导致**整单导出报错**，而不是退化成「丢弃字幕 + 警告」 | `export/export.go:388-390` |
| 补-7 | VC-07 | `.gitignore` 里除 `/go/tests/` 还有全局 `**/*_test.go`，以后给 `internal/*` 加单测也会被吞掉，不只是「测试不在干净检出」 | `.gitignore:75-76` |

### 建议顺序（复核后）

1. VC-02 字幕静默丢失 —— 改动最小，用户可感知，先止血。
2. VC-04 —— 两行改完，顺带修 补-5 的路径误判。
3. VC-01 —— 按「音频兼容性 + 代理产物复检」重做判定，把 补-1/2/3 一并纳入。
4. VC-03 —— 触发前提窄（需系统解压工具全失败 + 恶意包），但改动只是「校验链接目标不越界」，成本低，可顺手做。
5. VC-06 的数值校验（负值/NaN/未知 mode 白名单）单独一档，不与「混合裁剪时间戳」混做。
6. VC-05、VC-07 按原文节奏。

## 落地状态（2026-11-29）

按上面「建议顺序」改完，改动在工作区。下表把「已修」和「未动」分开记，免得下次打开把已修项当待办又做一遍。用例文件按仓库约定留在本机（`.gitignore` 忽略 `**/*_test.go`），不进版本库。

| 编号 | 状态 | 落地位置 | 覆盖用例 |
| --- | --- | --- | --- |
| VC-01 | 已修 | `video/probe.go`：`NeedsProxy` 改为「容器 + 视频编码 + 音轨编码」三项判定（`containerPlayable` / `audioCodecPlayable`），顺带处理补-1/补-3，并按补-4 删掉恒真的 `CanFastTrim`；`preview/media.go`：remux 改「视频复制 + 音轨转 AAC」，返回前用 `proxyPlayable` 复检产物，不合格落转码分支（补-2） | `TestAuditNeedsProxyCoversAudio`、`TestAuditProxyFallsBackToTranscode`、`TestAuditWebmNotForcedThroughProxy` |
| VC-02 | 已修 | `export/export.go`：新增 `exactSubtitleArgs` / `chapterCapable`，MP4/MOV/M4V 的文本字幕转 `mov_text` 保留，位图字幕与不支持的容器明确写 warnings（补-6 同源问题一并解决）；章节丢失也进 warnings；混合裁剪丢章节单独告警；`Request` 增加 `SubtitleCodecs`、`ChapterCount`，由 `app.go` 从 probe 结果透传 | `TestAuditExactKeepsMovTextSubtitle`、`TestAuditExactDropsBitmapSubtitleWithWarning` |
| VC-03 | 已修 | `updater/extract.go`：新增 `linkWithinRoot`（链接目标必须落在解压根内，绝对链接与非法的 `../` 一律拒绝）与 `ensureParentInside`（写入前用 `EvalSymlinks` 校验父目录），`extractZip`/`extractTarGz` 改为 `runAttempts`——每次换后端前 `resetDir`，不再在半成品目录里继续解压 | `TestAuditZipSymlinkEscapeRejected`、`TestAuditZipLegitFrameworkSymlinkKept`、`TestAuditZipAbsoluteLinkRejected` |
| VC-04 | 已修 | `ffmpeg/run.go`：`OutputOf` 改 `errors.As`；`export/export.go`：`readableError` 改 `readable{msg, err}` 包装（提示干净、链路完整）；新增 `ffmpeg/tail.go`，stderr 只留末尾 64KB 并带截断标记；补-5 的裸 `"disk"` 匹配已收窄到 ENOSPC 文案 | `TestAuditErrorChainKeepsFfmpegOutput`、`TestTailBufferKeepsBoundedTail` |
| VC-05 | 未动 | 复核结论是影响被写重了，且「1/2/4 路 seek vs 单进程多帧」需要实测数据才定方案。宁可先留观测点，也不拍脑袋改调度 | — |
| VC-06 | 部分 | 已做参数面：`normalizeRequest` 集中校验 mode 白名单、NaN/Inf、负起点（钳 0 后按钳位值算时长）、终点早于起点；`app.go` 的模式映射改成同一套白名单。**未做**：成片与请求时长的容差比较、混合裁剪拼接点的时间戳验证（`-avoid_negative_ts make_zero` 那条注释矛盾仍需样本实测） | `TestAuditExportRejectsBadParams` |
| VC-07 | 部分 | 已做：`ffmpeg.Resolve` 增加 `lookPathFn` / `fallbackDirsFn` 两个缝，两个失效用例重写（PATH 命中断言绝对路径，缺工具的三个分支移进 `internal/ffmpeg` 覆盖）；`release.yml:87,90` 改 here-string、Wails CLI 改为读 `go.mod` 的版本、setup-go 显式 `go/go.sum`；`package.sh:118,179` 改 here-string 并删除重复的 `component_src`/`copy_component`。**未做**：补-7 的 `.gitignore` 全局忽略（按仓库约定不改），因此测试仍只存在于本机 | `TestResolveUsesPathHit`、`TestResolveFallsBackToKnownDirs`、`TestResolveReportsMissingCommandSeparately` |

本轮验证（本机，macOS + Homebrew FFmpeg）：

| 检查 | 结果 |
| --- | --- |
| `go test ./...` | 通过。修复前是 4 条断言失败（`ffmpeg_regression_test.go` 两个用例），现已全部通过 |
| `go vet ./...`、`gofmt -l .` | 无输出 |
| `go/frontend` 下 `npm run build` | 成功，JS 339.12 kB / gzip 106.16 kB |
| `bash -n tools/*.sh`、`shellcheck -S warning tools/package.sh`、`release.yml` YAML 解析 | 全部通过 |

已知残留（本轮**没有**解决，别当成已完成）：

- `hevc` 仍在可播白名单里。macOS WKWebView 能硬解，Windows WebView2 要看有没有装 HEVC 扩展；打包端没有实机验证前不动它，否则每部 iPhone 视频都要多走一路转码。
- `Player.tsx` 的 `onError` 仍然只显示「无法直接预览」，没有「升级一次兼容转码」的请求通道。VC-01 把「代理产出不可播」这一层关掉了，WebView 侧的偶发解码失败仍无兜底。
- VC-05 的预览/缩略图资源预算与「导出取消后恢复预览」未实现，仍是复核时描述的那个窄场景（导出打断仍在生成的代理/缩略图后需要重开视频）。
- 混合裁剪的 `-avoid_negative_ts make_zero` 与注释矛盾未验证，缺 B 帧/长 GOP 切点样本。

## VC-01：预览成功条件应包含编码兼容性

**依据**

- `go/internal/video/probe.go:39-48,154` 用跨平台静态编码/容器白名单判断 `NeedsProxy`，没有考虑音轨、像素格式或当前 WebView 能力。
- `go/internal/preview/media.go:162-202`：先重封装为 MP4，只要 FFmpeg 返回成功且文件非空就返回；仅重封装失败才编码为 H.264/AAC。
- `go/frontend/src/components/Player.tsx:126-144`：`onError` 只显示不可预览，不向后端请求兼容转码。

**已执行复现**：生成 2 秒、160×90 的 MPEG-2/MKV 样本，调用当前 `preview.BuildProxy`。函数成功返回 MP4，但再用项目自己的 `video.Probe` 检查时，视频仍是 MPEG-2，`NeedsProxy=true`。这是代理兼容性判断不闭环的直接证据；没有把 ffprobe 结果等同于已做 WebView 实机播放测试。

**解决方案**：把代理策略分为“原文件可尝试播放”“容器不兼容但流可复制”“需要重编码”。只对确认兼容的流走 remux；处理默认音轨兼容性。播放器报告当前媒体代次的解码失败后，可升级一次 H.264/AAC/yuv420p 代理，失败后停止重试并说明原因。代理产物要探测编码和时长；ready 事件携带策略与失败原因。

**验收**：MPEG-2/MKV、H.264/MKV、视频兼容但音轨不兼容、HEVC/10-bit 等样本分别验证 remux/转码决策；在 macOS WebKit 与 Windows WebView2 试播；快速换文件后，旧代理不能替换新源或反复触发转码。

## VC-02：输出流变化必须明确告知，并限制混合裁剪适用范围

**依据**

- `go/internal/export/export.go:374-390`：精准模式只在 MKV 输出时映射字幕，MP4/MOV 不映射；传入的 `warnings` 参数未写入任何警告。
- `go/app.go:535-547` 仅把第一条音轨编码传给 `Request`；`go/internal/export/export.go:302-314` 据此决定是否适合混合裁剪，但实际映射的是所有音轨 `0:a?`。
- `go/internal/export/export.go:242-295`：混合策略重编码头部、复制主体再拼接，只映射第一视频流和音轨；未像纯复制路径一样保留源章节等信息，也未报告这些变化。

**已执行复现**：生成 4 秒 H.264 MP4，内含一条 `mov_text` 字幕；用 `ModeExact` 导出 0–3 秒 MP4。成片 `subtitleCount=0`，返回 `warnings=[]`。输出文件成功生成，但字幕静默丢失。

**解决方案**：在构建命令前生成统一的输出流计划，明确保留、转换和舍弃的轨道。MP4 中可兼容字幕应保留或转换；不能保留时在导出前后告知，并提供合适容器的选择。混合策略验证所有被映射音轨的编码、声道与采样信息及视频参数；不满足条件时显式回退并记录原因。字幕/章节/附加视频流的处理不能只依赖第一个 codec 字符串。

**验收**：有/无字幕、两条不同编码音轨、章节、额外视频流分别检查输入输出流清单；任何被舍弃内容都有可见警告。混合拼接还需解码拼接点附近的音视频检查连续性，不以 FFmpeg 退出码 0 代替完整正确性。

## VC-03：解压校验必须约束解析后的路径

**依据**

- `go/internal/updater/extract.go:135-183`：`extractZipGo` 接受未经约束的符号链接目标，随后用普通 `os.OpenFile` 写后续条目。
- `go/internal/updater/extract.go:208-216`：`safeJoin` 只做路径字符串清理及前缀检查，不解析中间符号链接。
- `go/internal/updater/extract.go:35-105` 的 tar Go 回退也直接创建链接；`108-132` 根据宿主工具是否存在选择不同实现，校验策略不统一。

**已执行复现**：在测试临时根下创建 `outside/`，ZIP 中先放 `escape -> ../outside`，再放 `escape/proof.txt`。只在测试进程中置空 PATH，使 `extractUpdatePackage` 走 Go 回退。返回错误为 nil，文件实际出现在解压目标目录之外的 `outside/proof.txt`。

前提是该压缩包进入解压流程；本实验没有绕过下载摘要校验，也没有验证系统 `ditto/unzip/tar` 的行为。哈希校验与解压路径约束是两个不同层面的保证。

**解决方案**：统一预检所有条目类型、名称、相对链接目标、重复条目与总展开大小。用根目录约束的文件操作或不跟随链接的写入机制；逐条确认父目录最终仍在目标内。合法 `.app` 内部相对链接需要保留，不能粗暴禁止所有链接。任一条目非法则中止并清理本次 staging；不同解压后端应遵守同一规则，失败后不要在已污染目录继续回退解压。

**验收**：父目录链接逃逸、同名链接与普通文件、绝对链接、`../`、合法 framework 相对链接、大量展开数据；目标目录之外无变化，失败时旧版本可继续使用。Windows 和 macOS 分别覆盖实际后端。

## VC-04：保留有界的原始错误链

**依据**

- `go/internal/export/export.go:96-101,446-462`：`readableError` 根据 FFmpeg 内容生成新的普通错误，没有包裹原始错误。
- `go/app.go:567-571` 希望通过 `ffmpeg.OutputOf(err)` 提取技术详情。
- `go/internal/ffmpeg/run.go:85-91`：`OutputOf` 只直接断言 `*Error`；同时 `Process` 和 `Run` 的 stderr 为无上限 `bytes.Buffer`。

**已执行复现**：构造含原始 codec 诊断的 `ffmpeg.Error`，经 `readableError` 转换后，`ffmpeg.OutputOf` 返回空字符串。前端技术详情因此缺失。

**解决方案**：用带用户提示和 `Unwrap` 的业务错误或 `%w` 保留原因；`OutputOf` 使用 `errors.As`。统一 FFmpeg 日志级别，并保留固定容量的尾部诊断缓冲，记录日志被截断标记；不要将完整长日志经 Wails 推给 UI。

**验收**：编码器缺失、输入损坏、无权限、空间不足和取消分别给出准确提示；详情仍有关键原始原因；模拟持续 stderr 输出时内存保持有界。磁盘错误判断不能因为路径中出现 `disk` 就误报空间不足。

## VC-05：给预览任务统一资源预算和可恢复生命周期

**依据**

- `go/internal/thumbnail/job.go:110-148` 为 15 个时间点分别启动 FFmpeg，最多 4 个并发，每个解码进程未限制线程。
- `go/app.go:205-218` 打开后同时启动缩略图和代理；`go/internal/preview/media.go:174-201` 的代理会处理完整视频，并在进入转码前可能先尝试一次整片 remux。
- `go/app.go:508-510` 导出前停止预览任务；`go/app.go:523-598` 的完成/失败/取消路径不恢复被中断的代理和缩略图。缩略图取消时也不会走正常 done 回调。

**影响**：长视频或外接机械盘可能承受多个随机 seek 加整片读取；多个 FFmpeg 的自动线程数会叠加。代理尚未生成时开始导出，再取消，会留下不可播放的原始源和未完成的时间轴，用户通常需要重新打开视频。

**解决方案**：建立每媒体代次的任务状态和总 CPU/I/O 预算，优先首屏预览，再补时间轴。比较 1/2/4 路 seek 抽帧与单进程多帧方案，按数据决定，不能假定单遍解码长片总是更快。限制总解码线程；必要时延迟/取消低优先级任务。导出结束后若仍是同一源，恢复未完成的预览；显式取消与失败都要有终态事件，避免 UI 一直 loading。

**验收**：SSD/外接 HDD、短片/长片各记录首张图和全部缩略图延迟、代理 ready 延迟、CPU、读取字节及取消延迟；导出前中后切换、失败、取消都不会把旧任务结果放到新视频中。此项未给出未经测量的加速倍数。

## VC-06：集中验证裁剪参数与成片契约

**依据**

- `go/app.go:449-463` 对未知模式默认 fast；`go/internal/export/export.go:62-94` 却对非 fast 值默认 exact，两层不变量不一致。
- `go/internal/export/export.go:69-85,465-470` 只检查区间差值，负起点在格式化时钳到 0，但持续时间仍可能按原负起点计算。
- `go/internal/export/export.go:116-149` 验证成片时只要求 duration > 0，不比较请求时长、轨道或解码有效性。
- `go/internal/export/export.go:258-274` 注释明确说主体不能使用 `-avoid_negative_ts`，实际命令仍传入 `make_zero`。这是应优先用样本验证的时间戳疑点，不能仅凭注释判定成片已损坏。

**解决方案**：在公共导出层白名单校验模式、有限数值、非负起点、起终点顺序及源时长；非法输入直接拒绝，避免两层不同 fallback。精准模式按帧时长定义容差，纯复制按 GOP 特性定义允许偏差；混合模式校验头/主体拼接的时间戳、时长和轨道一致性。异常结果留作诊断或清理，不直接作为成功成片发布。

**验收**：负数、NaN/Inf（直接 Go 调用）、未知模式、超过源时长、VFR、B 帧、长 GOP 和 MKV/MP4 切点样本；记录请求/实际时长、首帧与拼接点解码结果。保留现有“绝不覆盖源文件/已存在目标”的 `PublishNoReplace` 保护。

## VC-07：验证入口和发布工具要与干净检出保持一致

**本机验证发现**

- `go test ./...` 失败，集中在 `TestResolveChecksPathAndReturnsBareNames` 和 `TestResolveReportsMissingCommandSeparately`（后者含两个子例）。前者期待裸命令名，当前 `Resolve` 返回解析后的路径；后者只隔离 PATH，但 macOS 实现仍会查 `/opt/homebrew/bin` 等位置。本机已安装 FFmpeg，因此这些断言不成立。
- `go/internal/ffmpeg/ffmpeg.go:20-66` 的绝对路径和 GUI 启动 fallback 是合理现有行为，不能为通过旧测试退回裸命令名。
- `git ls-files '*_test.go'` 无输出；本地 `go/tests/` 被 `.gitignore:75` 忽略，因此这批回归测试不在干净检出中。README 的测试说明与可分发验证能力存在落差。
- 6 个依赖媒体素材的 smoke 用例因素材缺失跳过；发布 workflow 当前只有构建与布局断言。

**共享脚本发现**

四仓共用脚本与契约已逐字验证一致，当前目录和包名不需要重新设计。仍有以下边界：

- `.github/workflows/release.yml:85-90` 的 `echo "$names" | grep -q` 在长名单早命中时仍可能导致 SIGPIPE；将 unzip 结果先放进变量没有完全消除写端问题。Bash 20,000 行同构名单实测匹配存在却返回 141。当前小型应用包是否触发取决于实际名单长度。
- `tools/package.sh:83-100,135-152` 存在重复组件函数定义，属于四仓同步维护的债务；本项目的模板 A 不运行组件复制分支。
- `.github/workflows/release.yml:60-64` 的 Wails CLI 使用 `@latest`；setup-go 未显式配置 `go/go.sum` 缓存键。

**复核补充（2026-11-29）**

- `release.yml:92` 的 `stray="$(echo "$names" | grep -v ...)"` 是同一形态，但带 `|| true` 不参与判定，所以只需改 87/90 两处；为一致性可一并换成 here-string。
- setup-go 那条价值有限：`cache: true` 的默认缓存键本来就包含 `go.sum`，显式写 `cache-dependency-path` 只是把隐式约定写明白。
- `.gitignore` 除 `/go/tests/` 还有全局 `**/*_test.go`（见补-7），因此「测试不进版本库」是硬约定：可重复验证只能落在 CI 入口或本机脚本上，任何单测都不该指望入库。

**解决方案**：先让本地验证可重复：为二进制定位器注入搜索路径/文件存在检查，测试 GUI fallback 与 PATH 命中两个分支；用合成小样本替代仅依赖私人素材。按仓库策略提供不依赖被忽略目录的可重复 smoke 命令或现有 CI 验证入口。本次不修改 `.gitignore`，也不强制添加被忽略测试。后续是否维护正式测试资产需要遵循仓库规则。

发布前执行这些验证与前端构建；固定 Wails CLI 到模块版本并补缓存路径。归档断言用名单文件或 here-string；四仓统一删除重复定义并检查模板摘要。正式验收包含干净 checkout 的 Windows/macOS 构建、解压启动及旧版更新至新包布局。

**跨仓同步：修法与实测边界已定稿（2026-11-27，grabber 仓已落地；本仓待落地）**

grabber 仓已按同一份文件改完，可直接作为四仓模板：断言统一改成「先落名单 → here-string」，即先 `names="$(unzip -Z1 "$zip")"`，再 `grep -q "^${PRODUCT}/tools/" <<<"$names"`。here-string 不经过写端进程，`grep -q` 一命中就退出也不会再顶出 141。

- 复现边界（4000 条目归档、tools 条目排在最前、总量远超管道缓冲）：旧写法 `printf '%s\n' "$names" | grep -q …` 在匹配**存在**时返回 1，即漏检；新写法返回 0。触发条件是「shell 内建 echo/printf 往管道灌大变量 + 匹配在前」，随条目数增长放大。
- 另一条边界：由 `unzip -Z1` 直接产出、不经变量回灌的写法，本机未复现 141（unzip 自己承担了写端行为），但仍一并改成 here-string——判定结果不应取决于写端是谁、缓冲多大。
- 本仓实际位置：`.github/workflows/release.yml:87,90` 是 `echo "$names" | grep -q / -qx`，断言归档根有 `videocut.app/Contents/MacOS/videocut` 与 `videocut.exe`；`tools/package.sh:118,179` 仍是 `printf '%s\n' … | grep -q`，属模板 B 分支，本仓不执行但要随四仓同步改掉。
- 本项目是模板 A，生效的是那两条「必须存在」的断言：命中在前被顶成 141 时走 `|| die` 一侧，表现为**误报失败、发版中断**，不是静默漏检。两个方向都要在验收里覆盖。
- 验收补充：除「长名单早/晚命中」外，各造一份 tools 在前、tools 在后的归档，确认漏检方向（本该 die 却静默通过）与误报方向（本该通过却 die）都不再出现。

## 已完成验证

| 检查 | 结果 |
| --- | --- |
| `go/` 下 `go test ./...` | 非零退出；19 passed、4 failed 统计条目（包括父测试）、6 skipped。失败原因如 VC-07；未归因于本次文档或最近结构迁移 |
| 定向 `go test ./tests -run 'TestResolveChecksPathAndReturnsBareNames\|TestResolveReportsMissingCommandSeparately' -v` | 原始日志确认裸路径断言和系统 fallback 干扰 |
| `go/` 下 `go vet ./...` | 退出码 0 |
| `go/frontend/` 下 `npm run build` | 成功；JS 339.12 kB / gzip 106.16 kB |
| `TestOptimizationAuditRealMedia`（临时用例） | 精准 MP4 字幕丢失且 warnings 为空；代理仍被自身判定 NeedsProxy；原始诊断丢失 |
| `TestOptimizationAuditArchiveSymlink`（临时用例） | Go 回退解压成功但沿链接写出目标目录；影响仅限测试临时根 |
| `bash -n tools/common.sh tools/build.sh tools/package.sh` | 退出码 0 |
| 四仓模板比对及 20,000 行归档名单管道实验 | 模板一致；存在匹配的管道返回 141 |

未执行 Windows 实机、桌面 WebView 播放与视觉检查、用户长片压力测试、实际安装/更新或完整发布流水线。上述编解码、界面和性能验收场景应在实施优化后补齐；当前构建成功不能替代这些结论。
