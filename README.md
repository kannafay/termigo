<img src="build/icons/master/termigo.png" width="92" alt="Termigo">

# Termigo

Termigo 是一款面向 Windows 的 SSH 桌面客户端，提供安装版和便携版。

在工作台输入 `user@host` 或 `user@host:2222` 即可连接。用主机库保存常用地址、分组和收藏。SSH 和本地 PowerShell 可以在不同标签中同时运行。

## 运行

当前版本面向 Windows x64，需要 WebView2 运行时。连接远程主机还需要系统的 OpenSSH 客户端。

| 版本 | 启动方式 | 数据目录 |
| --- | --- | --- |
| 安装版 | 运行安装程序，从开始菜单打开 | `%APPDATA%\Termigo` |
| 便携版 | 完整解压 ZIP，保留与程序同目录的 `portable.flag` | 程序旁的 `data` |

也可用 `Termigo.exe --portable` 启动便携模式。两个模式分别保存主机列表、SSH 主机指纹和界面偏好。卸载时保留用户数据。

程序使用独立的 `known_hosts`，不读取系统或个人 SSH 配置文件。首次连接请核对主机指纹。密码在终端中输入，主机库不保存密码。系统 SSH 客户端仍可使用本机默认密钥和代理程序。

## 开发

准备 Go 1.26 或更高版本、Node.js 24、npm 和 PowerShell 7。在仓库根目录运行以下命令。首次构建自动安装项目内的 Wails 3 CLI 和前端依赖。

| 命令 | 用途 |
| --- | --- |
| `.\build.ps1 dev` | 启动桌面开发窗口，支持 Vue 热更新，使用 `bin/dev/data` |
| `.\build.ps1 run` | 构建并启动标准版 |
| `.\build.ps1 test` | 前端类型检查与构建、Go 静态检查和测试 |
| `.\build.ps1 icons` | 强制重新生成图标，无损压缩并逐像素验证 RGBA |
| `.\build.ps1 build` | 生成 `bin/Termigo.exe` |
| `.\build.ps1 package` | 测试并输出便携 ZIP 和安装程序，需要 NSIS 3 |

桌面入口在 `cmd/termigo`，启动时手动组装 `internal/config`、`internal/host` 和 `internal/session`。前端采用 Vue 3、TypeScript、Reka UI、Tailwind CSS 和 xterm.js。Wails 生成的接口位于 `frontend/bindings`。

替换品牌图标时，先备份原件，再更新 `build/icons/source/termigo.png`。构建脚本会无损压缩原图，按透明边界生成方形母版 `build/icons/master/termigo.png`。原图、生成器和输出文件都未变化时，常规构建会复用压缩结果。

Windows 使用 `build/windows/termigo.ico` 中的 19 个尺寸。应用内图标按尺寸存放在 `frontend/public/icons/<尺寸>/termigo.png`。工作台的 512 px 图标由母版直接缩放，顶栏、托盘和网页标签复用 ICO 中的 56、64、84、128 和 256 px PNG 数据。

## 后续计划

分屏终端、按主机配置代理、SFTP 文件管理和远程开发工作区。
