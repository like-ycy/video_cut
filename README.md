# 视频裁剪（videocut）

一个本地运行的桌面视频裁剪工具。基于 [Wails v3](https://v3.wails.io/)（Go + WebView），界面用 React 编写，媒体处理全部交给本机已安装的 FFmpeg。

打开视频 → 拖动或输入时间码选定片段 → 选择导出模式 → 保存。整个过程不联网裁剪、不上传，原始文件永不被覆盖。

---

## 功能特性

- **打开方式**：点击按钮选择文件，或直接把视频拖到窗口里（一次一个）
- **缩略图时间轴**：自动抽取 15 张缩略图铺满时间轴，可拖动两端手柄调整区间，拖动时播放器跟随跳转
- **时间码输入**：支持精确到毫秒的手动输入（如 `00:01:23.500`），带实时校验
- **滚轮微调时间码**：点击输入框把光标落到时/分/秒某一段后滚动滚轮，按段步进增减（秒段 ±1 秒、分段 ±1 分、时段 ±1 小时），自动进位借位；结果以视频时长封顶，时段越界则不动，分/秒段钳制在末尾。仅在聚焦时响应，纯悬停滚动不会误调
- **键盘快进快退**：点击播放区域使其获得焦点后，`←` / `→` 各快退/快进 3 秒，便于逐段定位裁剪点；方向键仅在此区域内生效，不影响其他界面
- **兼容性兜底**：遇到 WebView 无法直接播放的编码（如 MKV + 非 H.264），后台自动生成预览代理用于播放，**导出仍使用原始文件**，画质不受影响
- **两种导出模式**：极速（优先流复制）与精准（重编码），见[导出模式对比](#导出模式对比)
- **目录选择导出**：导出时弹出目录选择对话框。选源视频所在目录时，导出成功后用裁剪结果原地替换原文件；选其他目录（如从移动硬盘导到本机固态）时保留原文件名、不覆盖已有文件，也避免了边读边写移动硬盘导致的速度骤降
- **安全落盘**：先写同目录临时文件，校验体积与真实时长后原子改名；同目录导出成功即替换原文件，替换失败时自动另存为 `_trimmed` 并保留原文件，任何情况下都不会先删旧文件
- **进度与耗时预估**：精准模式实时显示百分比和预计剩余时间，可随时取消
- **导出保护**：导出过程中关闭窗口会二次确认，避免任务被意外中断
- **亮暗主题**：支持亮色 / 暗色 / 跟随系统三种模式，偏好持久化在本地
- **应用内更新**：启动后自动检查 GitHub Releases 新版本，可一键下载、校验并替换当前应用后重启

---

## 技术栈

| 层 | 选型 |
| --- | --- |
| 桌面框架 | Wails v3.1（Go 1.27） |
| 前端 | React 19 + TypeScript + Vite 8 |
| 样式 | Tailwind CSS 4 |
| UI 组件 | [xwang-ui](https://github.com/like-ycy/xwang-ui) v0.1.1（GitHub 依赖，封装 Radix primitives）+ lucide-react |
| 媒体处理 | 系统 PATH 中的 `ffmpeg` / `ffprobe` |
| 平台支持 | macOS、Windows、Linux |

---

## 环境要求

| 依赖 | 说明 |
| --- | --- |
| Go | 1.27 及以上（`go version` 查看） |
| Node.js | 18 及以上，用于构建前端 |
| FFmpeg | **必需**。且 `ffmpeg`、`ffprobe` 两个命令都必须能从系统 PATH 中找到 |
| Wails CLI | 可选，用于 `wails3 task dev` / `wails3 task package` |

安装 FFmpeg：

```bash
# macOS
brew install ffmpeg

# Windows（需手动把 ffmpeg/bin 加入 PATH）
winget install Gyan.FFmpeg

# Ubuntu / Debian
sudo apt install ffmpeg
```

验证：

```bash
ffmpeg -version
ffprobe -version
```

安装 Wails CLI：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

---

## 快速开始

```bash
# 1. 开发模式（前端热重载；首次会自动执行 npm ci）
cd go && wails3 task dev

# 2. 发布构建：wails3 构建 → 组装 dist → 归档，一条命令
tools/build.sh

# 只重新组装与归档（复用 go/build/bin 里已有产物）
tools/build.sh --package-only

# 指定版本号（默认取 git tag，无 tag 时 0.0.0-dev）
tools/build.sh -v 1.2.0
```

产物：

| 路径 | 内容 |
|---|---|
| `go/build/bin/videocut.app` / `videocut.exe` | wails 原生产物 |
| `dist/videocut/` | 分发目录（运行时路径契约） |
| `dist/release/videocut_{ver}_{goos}_{arch}.zip` | 发布归档，解压即用 |

> `npm ci` 需要能访问 `github.com`：前端依赖里的 `xwang-ui` 是以 git 方式引用的公共组件库。

直接调 wails3 任务也可以，版本号通过 `VERSION_ARG` 注入：

```bash
cd go
wails3 task package VERSION_ARG=0.1.12
```

---

## 项目结构

```
video_cut/
├── go/                      # Go 模块根 = Wails 项目根
│   ├── main.go              # 入口：窗口配置、静态资源、媒体服务挂载、关闭前确认
│   ├── app.go               # 暴露给前端的绑定方法，以及全部事件名定义
│   ├── build/config.yml     # Wails v3 项目配置（info、dev_mode）
│   ├── Taskfile.yml         # Wails v3 构建任务入口
│   ├── frontend/
│   │   ├── src/
│   │   │   ├── App.tsx      # 主界面状态编排、后端事件订阅
│   │   │   ├── components/  # 业务组件：播放器、缩略图时间轴、时间码行、顶栏/底栏、导出/更新浮层
│   │   │   │                # （按钮、输入框、弹窗、进度等通用组件来自 xwang-ui）
│   │   │   ├── hooks/       # useTheme 等前端 hooks
│   │   │   ├── lib/         # 时间码解析格式化、主题偏好
│   │   │   └── types.ts     # 与 Go 结构体对应的前端类型
│   │   └── wailsjs/         # Wails v3 自动生成的 TypeScript 绑定（刻意入库，勿手动编辑）
│   ├── internal/
│   │   ├── appearance/      # 读取系统外观（macOS 原生 AppleInterfaceStyle）
│   │   ├── export/          # 两种模式的裁剪导出
│   │   ├── ffmpeg/          # ffmpeg / ffprobe 可用性检查与进程执行
│   │   ├── fsutil/          # 临时文件、原子落盘、跨平台「在文件夹中显示」
│   │   ├── preview/         # 本地媒体 HTTP 服务 + 预览代理生成
│   │   ├── thumbnail/       # 缩略图批量生成与取消
│   │   ├── updater/         # GitHub Releases 检查、下载、校验、替换重启
│   │   ├── version/         # 版本号与语义化比较（CI 经 ldflags 注入）
│   │   └── video/           # ffprobe 探测，解析媒体信息并判断能否直接播放
│   ├── build/               # Wails 资源（appicon、darwin/、windows/）
│   └── tests/               # Go 回归/冒烟测试；testdata/ 放本地联调样本（不入库）
├── tools/                   # 构建与打包脚本：build.sh、package.sh 及对应 .ps1
├── docs/                    # 打包契约等设计文档
├── dist/                    # 组装目录与归档（不提交）
└── .github/workflows/       # 打 tag 自动发布到 GitHub Releases
```

---

## 导出模式对比

| | 极速模式（`fast`） | 精准模式（`exact`） |
| --- | --- | --- |
| 原理 | 优先流复制，符合条件的 H.264 素材按安全接点裁剪 | 重编码 `libx264 -crf 18` + `aac 192k` |
| 速度 | 通常只需复制主体，整段重编码时耗时更长 | 慢，取决于 CPU 与视频长度 |
| 画质 | 复制部分保留原画质，重编码部分有少量损失 | 肉眼基本无损，有极小代损 |
| 切点精度 | 混合裁剪按所选起点接续，纯复制可能从较早的关键帧开始 | 严格按所选时间裁剪 |
| 进度显示 | 整段重编码时显示百分比与剩余时间 | 有百分比与剩余时间 |
| 字幕 | 尽量保留，失败时提示未保留 | 仅 MKV 输出保留字幕轨 |
| 适用 | 只要大致切掉头尾、追求速度与原画质 | 需要精确时间点、或源文件极速模式失败 |

H.264 搭配 AAC 或无音轨、且没有字幕轨时，极速模式在选区起点之后最多寻找 30 秒内的独立解码刷新帧（IDR）。它重编码起点到 IDR 之前的画面，从 IDR 开始复制余下视频，音轨一次复制。选区中没有合适的 IDR、画面带旋转信息或无法安全拼接时，程序自动重编码所选片段并说明原因。其他素材沿用流复制，优先保留全部流。封装失败时尝试保留视频和音频，并提示未保留的内容。

---

## 架构说明

### 媒体服务

WebView 不能直接通过 `file://` 播放本地文件，因此应用启动时会额外在 `127.0.0.1` 的随机端口起一个独立的 HTTP 服务：

- `/media/current` — 当前视频（支持 Range 请求，可拖动跳转）
- `/media/thumbs/*.jpg` — 缩略图目录，做文件名白名单与路径校验，防止目录穿越

之所以不复用 Wails 的资源服务器：开发模式下页面由 Vite 提供，`/media/*` 会被 Vite 的 SPA fallback 拦截成 `index.html`。独立端口可以保证开发模式与生产模式行为一致。

### 前后端通信

前端通过 `@wailsio/runtime` 的 `Events.On` 订阅后端事件（回调参数为 `{ name, data }`，业务只消费 `data`），所有事件都带 `seq` 序号——切换视频或发起新导出时序号递增，前端据此丢弃过期消息，避免旧任务的进度条串台。

| 事件 | 时机 |
| --- | --- |
| `video:opened` | 视频探测成功，携带媒体信息 |
| `video:failed` | 打开失败，携带可读的中文原因 |
| `preview:ready` | 预览代理生成完成（或失败） |
| `thumb:progress` / `thumb:done` | 缩略图生成进度与结果 |
| `export:start` / `export:progress` / `export:done` / `export:failed` | 导出生命周期 |
| `update:available` / `update:progress` / `update:done` / `update:failed` | 应用更新检查与下载 |

### 导出流程

```
选择区间 → 弹出目录选择对话框（同目录替换原文件，跨目录保留原文件名）→ 生成目标路径
        → 同目录创建临时文件（保留原扩展名，供 FFmpeg 推断封装格式）
        → 执行 FFmpeg → 校验输出体积与真实时长
        → 同目录导出：原子替换原文件
        → 跨目录导出：原子改名落盘，不覆盖已有文件
        → 替换失败：另存为 _trimmed，原文件保持不动
        → 失败或取消时清理临时文件
```

### 主题

前端在 `light` / `dark` / `system` 三者间切换，偏好写入 `localStorage`。`system` 模式下优先读原生 `GetSystemAppearance`（macOS 读 `AppleInterfaceStyle`，避免 WKWebView 的 `prefers-color-scheme` 误判），其他平台回退 `matchMedia`。

### 应用更新

1. 启动后约 2 秒异步请求 GitHub Releases `latest`，与 `internal/version` 中的当前版本比较
2. 仅当版本更高 **且** 存在当前平台资产（优先 `videocut_<version>_<goos>_<goarch>.zip`，兼容旧 `.tar.gz`）时提示可更新
3. 下载可选国内镜像加速；完成后按 Release 资产的 SHA-256 digest 校验
4. 安装时后台脚本等待当前进程退出后替换应用本体（macOS 替换 `.app`，Windows 替换可执行文件），再重新拉起
5. 导出进行中禁止触发安装，避免打断任务

本地若用 `wails3 task dev`，应用包通常不是标准安装形态，更新流程仅适合正式构建产物联调。

---

## 发布流程

推送符合 `vMAJOR.MINOR.PATCH` 的 tag 会触发 `.github/workflows/release.yml`：

1. 分别在 macOS（arm64 / amd64）与 Windows（amd64）上构建，版本号经 `-ldflags` 注入
2. 打包为 `videocut_<version>_<os>_<arch>.zip`（系统解压一次直接得到 `.app` / `.exe`）
3. 生成 `SHA256SUMS.txt` 并一并上传到 GitHub Release

应用内更新优先匹配 `.zip`，并兼容历史 `.tar.gz` 资产；若手动改资产名，需同步调整 `internal/updater` 的匹配逻辑。

---

## 常见问题

**打开视频时提示「未找到 ffmpeg 和 ffprobe」**
FFmpeg 没有安装。在终端执行 `which ffmpeg`（Windows 用 `where ffmpeg`）确认。若已通过 Homebrew 安装，应用会自动尝试 `/opt/homebrew/bin` 等常见目录，无需再手动配置 PATH。

**预览画面出不来，但可以裁剪**
说明该视频的编码或容器 WebView 播不了，且预览代理也生成失败。可以直接输入时间码后导出，不影响结果。

**导出后时长和我选的不一致**
极速模式采用纯复制时，起点可能对齐到较早的关键帧。混合裁剪的末尾也可能受帧重排影响而略长。需要严格按选区裁剪时可以使用「精准模式」。

**导出的文件没有字幕**
MP4 / MOV 对大多数字幕格式支持有限。需要保留字幕请选择 MKV 输出，并配合精准模式。

**会不会覆盖原文件？**
不会。代码层面有多重保护：源文件被列为禁止覆盖目标，目标路径已存在时自动追加序号，最终落盘用的是「不存在才创建」的原子操作。

**检查更新失败或一直转圈**
检查网络能否访问 `api.github.com` 与 `github.com`；下载阶段可勾选镜像加速。若当前平台在该 Release 中没有对应 zip/tar.gz，应用会提示未找到适用于本平台的更新包，可前往发布页手动下载。

**「跟随系统」主题不切换**
macOS 依赖原生外观读取；若从 Dock / Finder 启动后系统外观变了，前端会定时轮询纠正。也可在顶栏主题按钮上手动切换确认。

---

## 开发

```bash
go build ./...      # 编译检查
go vet ./...        # 静态检查
go test ./...       # 运行测试（含 tests/ 下的回归与冒烟用例）
```

前端单独调试（不启动 Go 后端，绑定方法不可用）：

```bash
cd frontend && npm run dev
```
