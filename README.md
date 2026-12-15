<img src="build/icons/master/termigo.png" width="92" alt="Termigo">

# Termigo

Termigo 是一款面向 Windows 的 SSH 桌面客户端，提供安装版和便携版。

在工作台输入 `user@host` 或 `user@host:2222` 即可连接。用主机库保存常用地址、分组和收藏。SSH 和本地 PowerShell 可以在不同标签中同时运行。

## 运行

当前版本面向 Windows x64，需要 WebView2 运行时。快速连接和未保存凭据的主机使用系统 OpenSSH 客户端。

| 版本 | 启动方式 | 数据目录 |
| --- | --- | --- |
| 安装版 | 运行安装程序，从开始菜单打开 | `%APPDATA%\Termigo` |
| 便携版 | 完整解压 ZIP，保留与程序同目录的 `portable.flag` | 程序旁的 `data` |

也可用 `Termigo.exe --portable` 启动便携模式。两个模式分别保存主机列表、SSH 主机指纹和界面偏好。卸载时保留用户数据。

点击窗口右上角的 × 或按 `Alt+F4` 可隐藏到系统托盘，会话继续运行。单击任务栏右下角的猫咪图标恢复窗口，右键可选择「显示 Termigo」「重启 Termigo」或「退出 Termigo」。重启和退出都会结束会话。重启时如有会话或未关闭的表单，会先请求确认。

在终端中选中文字后按 `Ctrl+C` 复制。没有选区时，`Ctrl+C` 仍可中断命令。`Ctrl+V` 粘贴，`Ctrl+Shift+A` 全选终端文本。

右键终端或按 `Shift+F10` 打开操作菜单。`Ctrl+Shift+F` 搜索当前分屏的输出和滚动历史，支持区分大小写。用 `Enter` 和 `Shift+Enter` 前后查找，按 `Esc` 返回终端。

右键会话标签或终端，选择「向右分屏」或「向下分屏」，在同一标签内打开独立的本地终端或连接同一主机。拖动分隔线调整大小，双击均分。选择「关闭当前分屏」只结束当前会话，关闭标签会结束其中所有会话。SSH 端口转发由初始会话持有，关闭它会释放端口。

## SSH 认证

首次连接前请向管理员核对服务器指纹。Termigo 在数据目录的 `known_hosts` 中记录已信任的主机，不读取个人 SSH 配置。

| 认证方式 | 默认行为 | 可选操作 |
| --- | --- | --- |
| 自动 | 由系统 OpenSSH 选择认证方式 | 快速连接也使用此方式 |
| 密码 | 在终端中输入 | 勾选「加密保存密码」 |
| 私钥 | 保存本机文件路径，在终端中输入口令 | 勾选「加密导入私钥」，按需填写私钥口令。导入后不再依赖源文件 |

首次加密保存时设置主密码，至少 8 个字符。重新启动后首次使用需解锁。可在「设置」中手动锁定，已建立的连接继续运行。隐藏到托盘会保留解锁状态。编辑主机时可更换或移除凭据。改变地址、端口或用户名时需重新提供凭据或移除原凭据。

便携版换电脑时请先退出程序，整体复制 `data` 目录，保留同一套 `hosts.json`、`vault.json` 和 `known_hosts`。**遗失主密码或原 `vault.json` 将无法恢复已保存的凭据。** 主机名称、用户名、地址和分组等信息仍以明文保存。

已保存凭据的主机使用内置 SSH 客户端，支持密码或私钥认证。依赖交互式验证的服务器可使用系统 OpenSSH。凭据库使用 [Argon2id](https://www.rfc-editor.org/rfc/rfc9106.html#section-4) 派生主密钥，使用 [AES-256-GCM](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce) 加密随机数据密钥和每台主机的凭据。

## 代理与跳板机

在「新建主机」或「编辑主机」底部打开「代理设置」，选择直连、HTTP 或 SOCKS5。填写代理地址和端口，点「确定」后保存主机。快速连接和未设置代理的主机保持直连。

HTTP 使用 [CONNECT](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6) 和可选的 Basic 认证，SOCKS5 支持用户名和密码认证。无需认证时留空代理用户名。填写用户名后，每次连接时单独输入代理密码，密码不写入主机配置。请使用可信的代理和网络，代理认证发生在 SSH 握手之前。

目标域名交给代理解析。代理连接失败会终止本次连接。系统 OpenSSH 通过一次性本机通道使用代理，并按[原主机名和端口](https://man.openbsd.org/ssh_config#HostKeyAlias)校验指纹。

**单跳连接**　先在主机库中保存跳板机，再编辑目标主机，打开「代理设置 → 跳板机」，搜索并选中跳板机，确定后保存。若访问跳板机也需要 HTTP 或 SOCKS5 代理，在跳板机上配置即可。删除跳板机前，先将引用它的主机改为其他连接方式。

跳板机和目标主机分别认证，首次连接时请分别核对指纹。跳板机使用内置 SSH 客户端，可用凭据库、指定私钥文件或临时密码。跳板机选「自动」时使用临时密码。代理密码、临时密码和私钥口令只用于当次连接。目标主机沿用自己的认证方式。

## 端口转发

打开「新建主机」或「编辑主机」底部的「端口转发」，填入监听端口、目标地址和目标端口。可添加多条 TCP 规则，逐条启用、停用或删除。点「确定」后保存主机，下次从主机库打开时生效。正在运行的会话沿用原来的规则。

| 方向 | 监听位置 | 目标地址由谁访问 |
| --- | --- | --- |
| 本地转发 | 本机 `127.0.0.1` | SSH 服务器 |
| 远程转发 | 请求 SSH 服务器监听 `127.0.0.1` | 本机 |

例如，远程项目的预览服务运行在服务器的 `127.0.0.1:3000`。选择「本地转发」，将本地端口填为 `8080`，远程地址填为 `127.0.0.1`，目标端口填为 `3000`。SSH 连接后，在本机浏览器打开 `http://127.0.0.1:8080`。

远程转发会让服务器端的连接访问本地目标。仅在信任服务器并确认监听范围后启用。服务器的 [GatewayPorts](https://man.openbsd.org/sshd_config#GatewayPorts) 设置可能扩大监听范围。

转发随 SSH 会话结束而停止，隐藏到托盘会保留转发。通过跳板机连接时只启用目标主机的规则。若端口被占用或服务器拒绝建立监听，本次连接会停止。成功监听后，每次使用才会连接目标服务。系统 OpenSSH 使用 [`-L` 和 `-R`](https://man.openbsd.org/ssh#L)，内置 SSH 支持相同的两种方向。

## 保活与重连

内置 SSH 和系统 [OpenSSH](https://man.openbsd.org/ssh_config#ServerAliveInterval) 都启用 30 秒间隔的保活。到「设置」开启「已保存凭据的主机断线重连」，可让已保存密码或已导入私钥的主机在意外断网后自动建立新会话。此选项默认关闭。

重试间隔为 3、5、10 秒，等待时可立即重连或取消。正常退出、认证失败、指纹变化和需要交互验证时停止自动重试。重连不会恢复远端进程或重发命令。快速连接和未保存凭据的主机仍需手动重连，避免将系统 [OpenSSH 的认证错误](https://man.openbsd.org/ssh#EXIT_STATUS) 误判成断网。

## 开发

前端开发与验收遵循[前端设计规范](docs/frontend-design-standards-zh.md)。组件封装、工作区布局和终端交互的具体做法见 [Termigo 前端实现细则](docs/frontend-implementation-zh.md)。

准备 Go 1.26 或更高版本、Node.js 24、npm 和 PowerShell 7。在仓库根目录运行以下命令。首次构建自动安装项目内的 Wails 3 CLI 和前端依赖。

| 命令 | 用途 |
| --- | --- |
| `.\build.ps1 dev` | 启动或复用同一个开发窗口，Vue 和样式改动在原窗口热更新，数据保存在 `bin/dev/data` |
| `.\build.ps1 run` | 构建并启动标准版 |
| `.\build.ps1 test` | 前端类型检查、构建和终端交互逻辑测试，Go 静态检查和测试 |
| `.\build.ps1 icons` | 强制重新生成图标，无损压缩并逐像素验证 RGBA |
| `.\build.ps1 build` | 生成 `bin/Termigo.exe` |
| `.\build.ps1 package` | 测试并输出便携 ZIP 和安装程序，需要 NSIS 3 |

桌面入口在 `cmd/termigo`，启动时手动组装 `internal/config`、`internal/host` 和 `internal/session`。前端采用 Vue 3、TypeScript、Reka UI、Tailwind CSS 和 xterm.js。Wails 生成的接口位于 `frontend/bindings`。

应用图标使用正方形透明母版 `build/icons/master/termigo.png`。替换后运行 `.\build.ps1 icons`，提交母版和生成的 `build/windows/termigo.ico`。ICO 包含 19 个尺寸，供顶栏、托盘和网页标签按需读取。常规构建会自动检查并补齐图标。

工作台插画单独维护在 `frontend/src/assets/termigo-workspace.webp`，使用 512 × 425 像素的透明无损 WebP。重新生成应用图标不会覆盖插画。其他专用图标按 `termigo-<用途>.png` 命名。

## 开发进度

查看[开发路线图](docs/roadmap.md)，了解当前功能和 SSH、SFTP、远程开发的后续计划。
