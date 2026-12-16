# build 目录

存放应用打包所需的资源文件。`wails3 task package` 会读取这里的内容生成最终产物。

目录结构：

```
build/
├── appicon.png      # 应用图标源文件（1024×1024 推荐）
├── darwin/          # macOS 专有文件
├── windows/         # Windows 专有文件
└── bin/             # 构建产物输出目录（已由 .gitignore 排除，不入库）
```

---

## appicon.png

应用的图标源文件，位于 build 目录根下。

- 建议提供 **1024×1024** 的 PNG
- 更换方式：直接替换 `appicon.png`，然后重新执行 `wails3 task package`
- 缺失时 Wails 会生成一个默认图标

---

## darwin（macOS）

| 文件 | 说明 |
| --- | --- |
| `Info.plist` | wails3 打包 .app 时使用的主 plist 文件 |
| `icons.icns` | 由 `appicon.png` 生成的 macOS 图标 |

可以在这里声明权限、文件类型关联、最低系统版本等。例如需要访问"下载"目录时，在 `Info.plist` 中补充 `NSDocumentsFolderUsageDescription` 之类的键值。

改动后想恢复默认：删掉对应文件，重新执行 `wails3 task common:generate:icons` 或 `wails3 task package`。

> v3 的构建任务在 `go/Taskfile.yml` 与 `go/build/*/Taskfile.yml`；macOS 与 Windows 的资源分别来自 `build/darwin`、`build/windows`。

---

## windows（Windows）

| 文件 | 说明 |
| --- | --- |
| `icon.ico` | 应用图标（EXE 与窗口图标）。**若缺失，Wails 会用 `appicon.png` 自动生成一个新的** |
| `info.json` | 应用元数据，用于安装包以及 EXE 属性里的"详细信息"（公司名、产品名、版本号、版权等） |
| `wails.exe.manifest` | 应用清单文件，声明 DPI 感知、所需权限级别等 |
| `installer/project.nsi` | NSIS 安装包脚本，仅 v2 时代遗留，v3 流程不使用 |
| `installer/wails_tools.nsh` | NSIS 脚本依赖的辅助函数库，一般无需改动 |

想定制版本号或公司信息，改 `info.json` 即可；想定制安装流程（快捷方式、安装目录、许可协议页），改 `installer/project.nsi`。

改动后想恢复默认：删掉对应文件，重新执行 `wails3 task windows:build`。

---

## 常用构建命令

在项目根目录执行：

```bash
wails3 task package                    # 构建当前平台并打包成 .app / .exe，产物在 build/bin/
wails3 task build                      # 只编译二进制
wails3 task windows:build              # 交叉编译 Windows x64 可执行文件
wails3 task dev                        # 开发模式（Vite 热更新）
```

构建脚本 `tools/build.sh` / `build.ps1` 会注入版本号并调用这些任务。

交叉编译 Windows 需要本机装有对应工具链，交叉编译 macOS 则要求构建机上已安装 Xcode 命令行工具。

更多构建选项见 [Wails v3 官方文档](https://v3.wails.io/)。
