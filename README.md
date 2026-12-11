# Text Viewer

<img src="resources/icon.png" width="96" height="96" alt="Text Viewer icon">

使用 Go 和 `github.com/egoist/mygo v1.0.0-beta.12` 编写的原生桌面文本查看编辑器。默认只读，适合快速查看中文文本、源码、配置和日志。

- 行号、当前行高亮、按文件名识别语法高亮。
- 文件对话框、拖入文件、命令行打开；打开对话框优先显示文本文件，另存为新文件且未写扩展名时自动补 `.txt`；一个窗口可打开多个文件并通过标签切换。
- 再次启动或从文件管理器打开文件时复用已运行的窗口，并把文件记入系统最近使用列表。
- 查找、匹配高亮、正则搜索、跳转行号。
- 切换编辑、撤销重做、手动保存、另存为；重新解码或关闭文件前处理未保存修改。
- 底部编码菜单：UTF-8、UTF-8 BOM、GB2312、GBK、GB18030、Big5、UTF-16 LE / BE。
- 自动换行、字号调整，以及跟随系统、浅色和深色主题。
- 工具栏“关于”：应用版本、项目地址、MyGo 链接及 Apache License 2.0 许可证信息。
- 简体中文、繁體中文和 English 界面，在“显示 → 语言”中切换，也可选择跟随系统；手动选择会自动记住，命令行 `-h` 和参数错误也使用相同语言。
- 保留原换行格式和 UTF-16 BOM 状态；临时文件写入后替换，保存前检查外部修改。

工具栏图标来自 [mygoicons](https://github.com/Cyenoch/mygoicons) 的 Lucide 图标集。第三方组件及许可证清单见 [THIRD-PARTY-LICENSES](THIRD-PARTY-LICENSES)。

需要 **Go 1.27.3 或更高版本**，无需前端构建工具。使用 MyGo 原生 UI，不使用 WebView。

```sh
go mod download
go run .
go run . ./README.md
go run . ./README.md ./go.mod
go run . -encoding GB2312 ./中文文件.txt
go build -o dist/text-viewer .
```

普通 `go run` 的“关于”显示开发版本 `dev`；MyGo 构建会使用打包版本。直接使用 Go 构建时，也可注入版本号：

```sh
go build -ldflags "-X main.version=v1.0.0" -o dist/text-viewer .
```

Linux 运行时需要图形桌面和 GTK 4、OpenGL、Fontconfig 等系统动态库；Debian / Ubuntu 可安装 `libgtk-4-1 libgl1 libfontconfig1 fonts-noto-cjk`。需要中文字体才能完整显示中文。Windows 和 macOS 使用 MyGo 对应的原生后端。

## 构建与打包

使用 MyGo 自己的 CLI 完成跨平台编译和打包，不需要前端工具。CLI 通过 `go.mod` 的 `tool` 指令固定为 `v1.0.0-beta.12`，项目配置在 [mygo.json](mygo.json)。

```sh
make help
make build                    # 为当前系统/架构打包
make all VERSION=0.0.1         # 三种系统 × 两种架构，共六个目标
make linux VERSION=0.0.1       # 两种架构的 deb、rpm、tar.gz
make windows VERSION=0.0.1     # 两种架构的 exe
make macos VERSION=0.0.1       # 两种架构各一个 .app
make macos-universal          # 合并两种架构的 .app
make linux-arm64              # 单一目标
make windows-amd64
make macos-arm64
```

`make deb`、`make rpm` 都是 `make linux` 的别名，都会生成两种包。所有目标默认输出到 `dist/`，可通过 `OUT=其他目录` 修改；`VERSION` 默认 `0.0.1`，也可传入 `v0.0.1` 形式的标签。`make release` 等同于 `make all`。构建按目标顺序执行，避免 MyGo 为 Windows 临时生成的资源文件互相覆盖。

| 目录 | 产物 |
| --- | --- |
| `dist/linux-amd64/` | `text-viewer`、桌面条目、图标、`*_amd64.deb`、`*.x86_64.rpm`、`*.tar.gz`、安装脚本 |
| `dist/linux-arm64/` | `text-viewer`、桌面条目、图标、`*_arm64.deb`、`*.aarch64.rpm`、`*.tar.gz`、安装脚本 |
| `dist/windows-amd64/` | 带图标和版本资源的 `Text Viewer.exe`；工具可用时还有安装程序 |
| `dist/windows-arm64/` | ARM64 版本的同类产物 |
| `dist/darwin-amd64/` | Intel Mac 的 `Text Viewer.app`；在 macOS 上还有 DMG |
| `dist/darwin-arm64/` | Apple silicon 的 `Text Viewer.app`；在 macOS 上还有 DMG |
| `dist/darwin-universal/` | `make macos-universal` 生成的双架构应用 |

Linux 的 deb/rpm 由 MyGo 直接生成，无需 `dpkg-deb` 或 `rpmbuild`。包声明 GTK 4.14+、中文字体和原生 UI 所需的运行时依赖；`linux.webview=false` 避免引入 WebKitGTK 依赖。例如：

```sh
sudo apt install ./dist/linux-amd64/text-viewer_0.0.1_amd64.deb
sudo dnf install ./dist/linux-amd64/text-viewer-0.0.1-1.x86_64.rpm
```

跨平台编译不等于已在目标机器运行验证：Linux、Windows、macOS 的 amd64/arm64 都可以在当前机器编译；macOS 最低支持 13.0。macOS 的 DMG、Apple 签名和公证需在 Mac 上完成（也可另配 `macos.signCommand` 在其他系统签名）；从 Linux 交叉编译出的 `.app` 未完成 Apple 分发签名，发布前需补齐。Windows 安装程序需要 NSIS：Windows 主机构建时 MyGo 会按需下载，Linux/macOS 主机需预装 `makensis`，缺少时 MyGo 跳过安装程序，保留 exe 和应用资源。

其他构建选项可以透传：

```sh
make all BUILD_FLAGS="-skip-installer -skip-dmg"
make macos BUILD_FLAGS="-sign 'Developer ID Application: NAME (TEAMID)'"
go tool mygo build -platform linux/amd64,linux/arm64 -version 0.0.1
make dev
make check
```

版本、图标、文件关联、Linux 包依赖、macOS 签名等配置统一由 `mygo.json` 管理。“关于”、Windows 文件版本和安装包使用同一个 MyGo 版本号。

### 自动发布

推送 `v*` 标签会触发 `.github/workflows/release.yml`。工作流先运行 `make check`，再用 `mygo build` 交叉编译 Linux amd64/arm64、Windows amd64/arm64 和 macOS universal，并发布：

- Linux：两种架构各一个 `.deb` 和 `.rpm`
- Windows：便携版 `text-viewer-<version>-windows.zip`，内含 `amd64/` 和 `arm64/` 两个 `Text Viewer.exe`；另有 `text-viewer-setup-<version>-amd64.exe` 和 `text-viewer-setup-<version>-arm64.exe` 安装程序
- macOS：`text-viewer-<version>-macos.zip`，内含双架构 `Text Viewer.app`
- `SHA256SUMS`

```sh
git tag v0.0.1
git push origin v0.0.1
```

macOS 产物未做 Apple 签名和公证；Windows 安装程序也未签名，SmartScreen 可能提示。如果需要可直接分发的 macOS `.app` 或 DMG，应在 macOS 上完成签名后再发布。

## 图标

图标以蓝色底板、带行号的高亮文档和金色编辑笔表现文本查看与编辑。可编辑源文件为 [resources/icon.svg](resources/icon.svg)，MyGo 使用其 1024×1024 PNG 制作 Windows 图标资源、macOS ICNS 和 Linux 桌面图标；应用窗口和“关于”使用同一图标。

```sh
make icons                    # 用 Go/MyGo 渲染 SVG，更新 resources/icon.png
make generate                 # 更新图标及 MyGo 多语言访问器
```

PNG 和 `locales/catalog_gen.go` 随源码保留，普通 `go build` / `go test` 无需先运行生成步骤。修改翻译后运行 `make generate`。

## 使用

切换语言会立即更新工具栏、菜单、状态栏、提示、“关于”和编辑器内置查找／跳行界面，并保留当前文件、未保存修改、光标和撤销记录。系统文件对话框的部分文案由操作系统决定。调试时可用 `MYGO_LOCALE=en`、`zh-Hans` 或 `zh-Hant` 指定本次运行的界面语言，不覆盖已保存的选择。

打开或拖入多个文件后，工具栏下方会出现标签栏；只打开一个文件时自动隐藏。每个文件保留各自的编辑状态、编码、光标、滚动位置和撤销记录；点击标签后可直接继续输入。重复打开同一文件会切换到已有标签；需要以其他编码重新读取时，使用底部编码菜单。关闭最后一个文件会留下空白窗口。关闭有修改的文件或窗口时，可选择保存、放弃或取消。窗口的位置、大小和最大化状态会自动记住，下次启动时恢复。

点击底部编码按钮可选择两种操作：

| 操作 | 行为 |
| --- | --- |
| 以此编码重新打开 | 从磁盘重新读取并解码；有未保存修改时先询问保存、放弃或取消 |
| 转换编码（下次保存生效） | 保持当前文字，选择保存编码并标记未保存；按保存后写入 |

顶部“打开编码”控制下一次打开文件的编码。无法自动识别时，可在此选择编码后重新打开。

自动识别优先使用 BOM 和有效 UTF-8，并根据字节模式识别部分无 BOM 的 UTF-16，再对 GB18030 与 Big5 进行启发式判断。旧中文编码的结果显示“推测”：GB2312、GBK 和 GB18030 的兼容区域无法可靠区分，乱码时应手动重新打开。没有明显字节特征的无 BOM UTF-16 也需手动指定。

GB2312 严格检查已分配字符和标点映射，不直接当作 GBK 使用。无效字节或目标编码无法表示的字符会报错，不会静默替换成 `?`。小文件打开时保留原始字节用于检测外部修改，大文件只保留内容摘要，避免长期占用第二份内存。超过 10 MiB 的文件以纯文本打开并关闭语法高亮，超过 256 MiB 的文件会直接拒绝打开，以免耗尽内存；尚未实现分块加载。

| 快捷键 | 操作 |
| --- | --- |
| Ctrl+O | 打开 |
| Ctrl+S / Ctrl+Shift+S | 保存 / 另存为 |
| Ctrl+W | 关闭当前文件 |
| Ctrl+Tab / Ctrl+Shift+Tab | 切换到下一个 / 上一个文件 |
| Ctrl+E | 编辑 / 只读 |
| Ctrl+F | 查找 |
| Ctrl+G | 跳转行 |
| F3 / Shift+F3 | 下一个 / 上一个匹配 |
| Ctrl+= / Ctrl+- / Ctrl+0 | 放大 / 缩小 / 重置字号 |

macOS 上通用快捷键使用 Command；切换文件仍使用 Control+Tab，跳行使用 Control+G。编辑器也支持其内置的选择、复制、撤销和重做快捷键。

```sh
go test ./...
go test -race ./...
go vet ./...
```

测试覆盖中文编码往返、严格 GB2312、BOM 和混合换行保存、外部修改保护，以及无窗口界面中的标签切换、关闭确认、只读切换、搜索跳行、底部编码转换和保存失败流程。
