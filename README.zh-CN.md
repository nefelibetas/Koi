# Koi

[English](README.md) | [简体中文](README.zh-CN.md)

Koi 是一款快速、键盘优先的 Windows 启动器，使用 Go 和 [MyGo](https://github.com/egoist/mygo) 构建。

它将应用和 NTFS 文件即时搜索、网页搜索、剪贴板历史、书签以及常用 Windows 系统操作集成在一个原生面板中，平时不打扰，需要时通过全局快捷键唤出。

<img src="images/home.png" alt="Koi 主页截图" width="800">

## 功能

- **应用即时搜索** — 索引已安装应用，支持名称、拼音和首字母匹配。Koi 运行期间会刷新应用列表，新安装的应用无需重启即可搜到。
- **NTFS 文件搜索** — 通过 MFT 扫描 NTFS 卷，并使用 USN Journal 保持搜索结果实时更新，同时将索引缓存到磁盘以加快启动。文件搜索需要管理员权限；如果取消 UAC 提权，Koi 会继续以普通权限运行，但不提供文件搜索。
- **主页混合搜索** — 在主页同时搜索应用和文件，使用 `Tab` / `Shift+Tab` 在“应用”和“文件”结果分组间切换。
- **搜索语法** — 在主页或文件搜索中输入过滤条件并以空格结束，条件会转为搜索栏下方的标记，不直接显示语法关键字。支持 `ext:pdf,docx`、`in:downloads`（也支持绝对路径）、`size:>100mb` / `size:1kb..10mb`、`date:today|yesterday|week|month|7d|2026-01-01..2026-02-01`、`is:dir` / `is:file` 以及 `-node_modules` 排除；可与关键词组合（如 `ext:pdf report`），也可只带条件浏览。未识别的写法仍按普通关键词搜索；存在文件条件时主页只显示文件结果。
- **常用优先** — 应用与文件搜索结果在相同匹配层级内按打开次数和最近使用时间排序，常用条目更靠前，不会压过更精确的匹配；使用记录最多保留 1000 条，保存在配置目录的 `usage.json`。
- **文件预览** — 显示文件结果时在右侧按需预览当前选中文件：文本开头 16 KB、PNG/JPEG/GIF 图片，以及目录和文件的类型、大小、修改时间、完整路径等属性；网络路径、二进制文件和超大图片只显示属性。切换选中项、切换页面或隐藏面板时取消过期加载。
- **网页搜索** — 内置必应、百度、Google 和 DuckDuckGo，并支持使用 `%s` 作为关键词占位符的自定义搜索引擎。搜索引擎站点图标会获取并缓存在本地。
- **内置小工具** — 在搜索框输入 `=2*(3+4)` 计算表达式、`ts` 查看或转换 Unix 时间戳、`b64` / `b64 -d` 编解码 Base64、`uuid` 生成 UUID v4、`hash` / `md5` / `sha1` / `sha256` 计算哈希。结果插在当前结果列表最前面，按 `Enter` 复制到剪贴板并保留面板；解析失败时回退普通搜索。
- **剪贴板历史** — 默认只在内存中记录文本、图片、文件列表及其他剪贴板格式，提供预览和元数据；可将条目复制回剪贴板或删除。历史最多保留 200 条或 32 MiB，超出后优先丢弃最旧的条目。可在设置中选择使用 Windows DPAPI 加密保存到磁盘（默认关闭，仅当前用户可解密；关闭后删除已保存的历史）。
- **书签与主页** — 固定应用、添加网址或本地路径书签、调整主页条目顺序，并在列表和网格布局之间切换。
- **Windows 集成** — 托盘图标、可配置全局快捷键、登录时以管理员权限启动、单实例运行，以及“以管理员身份运行”“复制路径”“打开文件位置”“打开方式”“属性”等右键操作。
- **原生界面** — 使用 MyGo `ui` 包构建的无边框亚克力面板，支持简体中文和英文界面。
- **索引诊断** — 设置页的“索引与诊断”分区展示索引条目数、忽略规则排除量、各卷 USN 状态、缓存文件大小和进程内存占用。

## 使用

启动 Koi 后，按下全局快捷键（默认 `Alt+Space`）显示或隐藏面板。直接输入即可搜索。点击右下角的设置按钮可以配置界面语言、快捷键、开机自启动、默认搜索引擎、主页布局和文件搜索忽略目录，并在“索引与诊断”中查看索引状态。

在主页或文件搜索中输入过滤条件并以空格结束，条件会转成搜索栏下方的标记（例如 `ext:pdf` 显示为“类型 PDF”）。点击标记的关闭按钮、在输入框为空时按 `Backspace`，或按 `Esc`（先清关键词，再清条件）可以移除条件。

输入 `=2*(3+4)`、`ts`、`b64 hello`、`uuid` 或 `hash hello` 可使用内置小工具；结果会出现在结果列表最前面，按 `Enter` 复制并保留面板。

| 快捷键 | 操作 |
| --- | --- |
| `Alt+Space` | 显示或隐藏 Koi（可在设置中修改） |
| `↑` / `↓` | 移动选中项（网格布局下也可用方向键导航） |
| `Tab` / `Shift+Tab` | 在主页混合搜索的“应用”和“文件”结果间切换 |
| `Enter` | 打开选中条目 |
| `Ctrl+Enter` | 以管理员身份运行选中的应用或固定应用（如适用） |
| `Backspace` | 输入框为空时删除最后一个过滤条件 |
| `Esc` | 关闭添加表单、先清关键词再清过滤条件、返回主页或隐藏面板 |
| 右键 | 打开选中条目的右键菜单 |

当 Koi 以管理员权限运行时，正常打开的项目会交给普通权限辅助进程执行，不会继承管理员令牌；选择“以管理员身份运行”时，则由辅助进程发起 UAC 提权。

## 环境要求

- Windows
- [Go](https://go.dev/) 1.27.3 或更高版本（以 `go.mod` 声明为准）
- 安装 Rust 工具链（含 Cargo），用于构建原生 NTFS 模块
- `bash`（Git Bash 或 WSL），用于运行 `scripts/build.sh`

MyGo CLI 已在 `go.mod` 中声明为 Go tool 依赖；下载模块后可直接通过 `go tool mygo` 使用，无需单独安装。

## 开发

```sh
git clone https://github.com/nefelibetas/Koi.git
cd Koi

# 运行开发构建
go tool mygo dev
```

构建 Windows 发布产物：

```sh
bash scripts/build.sh
```

构建产物会写入 `build/windows-amd64/`，包括 `Koi.exe` 和安装包（`Koi-setup-<version>-<arch>.exe`）。构建脚本会把 MyGo 生成的小写前缀 `koi-setup-*.exe` 重命名为 `Koi-` 前缀。

运行检查：

```sh
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo i18n check -generated
```

修改 `locales/en.json` 或 `locales/zh-Hans.json` 的文案后，需要重新生成 Go 目录：

```sh
go tool mygo generate
```

## 数据与文件

| 路径 | 内容 |
| --- | --- |
| `%APPDATA%\Koi\settings.json` | 用户设置：快捷键、主页布局与顺序、默认搜索引擎、忽略路径 |
| `%APPDATA%\Koi\locale` | 已保存的界面语言（MyGo 用户数据） |
| `%APPDATA%\Koi\bookmarks.json` | 书签与固定应用 |
| `%APPDATA%\Koi\search-engines.json` | 自定义网页搜索引擎 |
| `%APPDATA%\Koi\clipboard.dat` | 启用剪贴板历史持久化后保存的 DPAPI 加密历史（仅当前用户可解密） |
| `%LOCALAPPDATA%\Koi\files.db` | 缓存的 NTFS 文件索引 |
| `%LOCALAPPDATA%\Koi\icons\` | 缓存的搜索引擎站点图标 |
| 计划任务 `Koi` | 启用开机自启动时由任务计划程序管理的管理员启动任务 |

剪贴板历史默认只保存在内存中，不会写入磁盘；在设置中开启“保存剪贴板历史”后才会用 Windows DPAPI 加密写入 `%APPDATA%\Koi\clipboard.dat`，关闭开关会删除该文件。

## 性能对比

在同一台 Windows x64 设备（16 个逻辑核心，C: NTFS 卷）上于 2026-12-18 采集。内存为任务管理器中“内存”列（专用工作集）的约值，属于日常使用中的手动观察而非受控压测；空闲 CPU 为空闲采样期间进程 CPU 时间的平均值。Koi 使用默认配置（`GOGC=50`，未启用可选忽略路径）；Listary 的内存和 CPU 为其 4 个进程之和。

### 文件搜索模式与索引

| 应用 | 文件搜索模式 | 索引条目数 |
| :-: | :-: | :--: |
| Koi | NTFS MFT 全量扫描 + USN Journal 增量更新；内存索引 + 磁盘 `files.db` 快照（与 Everything 相同的内存 + 数据库模式） | 2,865,535 |
| Everything | NTFS MFT + USN Journal；运行时内存数据库，每日及退出时写入 `Everything.db` | 2,865,535 |
| Listary | 后台磁盘索引，自动索引 NTFS 卷并实时更新 | 2,865,535 |

### 内存与空闲 CPU

| 应用 | 空闲内存 | 大量文件结果时（约 8000+ 条） | 内存变化特性 | 空闲 CPU（单核 / 16 核平均） |
| :-: | :--: | :-: | :-: | :--: |
| Koi | 约 171 MiB | 观察约 245–260+ MiB | 大量文件结果时内存升至约 245–260+ MiB，未观察到随结果数继续明显增长；未验证存在固定硬上限。清空查询后回落至空闲水平 | 0.13% / 0.008% |
| Everything | 约 210 MiB | 稳定，波动约 10 MiB 内 | 无明显尖峰 | 0.21% / 0.013% |
| Listary | 约 217 MiB（4 个进程） | 稳定，波动约 10 MiB 内 | 无明显尖峰 | 0.30% / 0.019% |

三者索引条目数一致，均为 **2,865,535** 条（Koi 的 C: NTFS 卷统计：2,389,831 个文件 + 475,704 个目录，包含硬链接的各个名称及 NTFS `$` 元数据条目，未启用可选忽略路径）。空闲 CPU 为采样平均值，搜索、索引更新和垃圾回收会造成短时尖峰。数据仅供参考，实际占用会随软件版本、配置和系统活动变化。

## 项目结构

```text
.
├── main.go                 应用入口、提权与单实例初始化
├── internal/
│   ├── app/                启动器状态、窗口、托盘、设置、快捷键与提权辅助
│   ├── apps/               已安装应用目录、拼音搜索与图标缓存
│   ├── bookmarks/          书签存储
│   ├── clipboard/          剪贴板历史快照
│   ├── components/         共享 UI 组件
│   ├── design/             设计 token、样式与动效
│   ├── files/              NTFS 文件索引、过滤、增量更新与缓存
│   ├── icons/              内嵌 SVG 图标
│   ├── launcher/           页面/模式/动作/搜索引擎模型
│   ├── modules/ntfs/       原生 Rust NTFS 模块（MFT 与 USN Journal）
│   ├── pages/              输入、内容、工具栏、设置与剪贴板面板
│   ├── search/             共享文本搜索索引
│   └── shell/              Windows shell 集成、提权与自启动
├── locales/                zh-Hans 和 en 消息目录及生成的 Go 访问器
├── resources/              应用图标
└── scripts/                构建辅助脚本
```

## 致谢

- 使用 [MyGo](https://github.com/egoist/mygo) 构建。
- NTFS 解析使用 [ntfs-rs](https://github.com/nefelibetas/ntfs-rs)。
- 图标基于 [Lucide](https://lucide.dev/)，许可证见 `internal/icons/LICENSE`。
