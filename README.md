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

点击窗口右上角的 × 或按 `Alt+F4` 可隐藏到系统托盘，会话继续运行。单击任务栏右下角的猫咪图标恢复窗口，右键可选择「显示 Termigo」「重启 Termigo」或「退出 Termigo」。重启和退出都会结束会话。重启时如有会话或未关闭的表单，会先请求确认。

在终端中选中文字后按 `Ctrl+C` 复制。没有选区时，`Ctrl+C` 仍可中断命令。`Ctrl+V` 粘贴，`Ctrl+Shift+A` 全选终端文本。

程序使用独立的 `known_hosts`，不读取系统或个人 SSH 配置文件。首次连接请核对主机指纹。快速连接和已有主机默认使用「自动」，由系统 SSH 客户端选择默认密钥、代理或密码。选择「密码」时在终端中输入。选择「私钥」时指定本机私钥文件，口令在终端中输入，主机库只记录路径。换电脑或盘符后可重新选择文件。

## 开发

前端开发与验收遵循[前端设计规范](docs/frontend-design-standards-zh.md)。组件封装、工作区布局和终端交互的具体做法见 [Termigo 前端实现细则](docs/frontend-implementation-zh.md)。

准备 Go 1.26 或更高版本、Node.js 24、npm 和 PowerShell 7。在仓库根目录运行以下命令。首次构建自动安装项目内的 Wails 3 CLI 和前端依赖。

| 命令 | 用途 |
| --- | --- |
| `.\build.ps1 dev` | 启动或复用同一个开发窗口，Vue 和样式改动在原窗口热更新，数据保存在 `bin/dev/data` |
| `.\build.ps1 run` | 构建并启动标准版 |
| `.\build.ps1 test` | 前端类型检查与构建、Go 静态检查和测试 |
| `.\build.ps1 icons` | 强制重新生成图标，无损压缩并逐像素验证 RGBA |
| `.\build.ps1 build` | 生成 `bin/Termigo.exe` |
| `.\build.ps1 package` | 测试并输出便携 ZIP 和安装程序，需要 NSIS 3 |

桌面入口在 `cmd/termigo`，启动时手动组装 `internal/config`、`internal/host` 和 `internal/session`。前端采用 Vue 3、TypeScript、Reka UI、Tailwind CSS 和 xterm.js。Wails 生成的接口位于 `frontend/bindings`。

应用图标使用正方形透明母版 `build/icons/master/termigo.png`。替换后运行 `.\build.ps1 icons`，提交母版和生成的 `build/windows/termigo.ico`。ICO 包含 19 个尺寸，供顶栏、托盘和网页标签按需读取。常规构建会自动检查并补齐图标。

工作台插画单独维护在 `frontend/src/assets/termigo-workspace.webp`，使用 512 × 425 像素的透明无损 WebP。重新生成应用图标不会覆盖插画。其他专用图标按 `termigo-<用途>.png` 命名。

## 开发进度

查看[开发路线图](docs/roadmap.md)，了解当前功能和 SSH、SFTP、远程开发的后续计划。
