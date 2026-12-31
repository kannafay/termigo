# Windows x64 发布准备

## 构建

在 Windows x64 上按 [开发说明](../README.md) 准备环境，另装 NSIS 3。在 PowerShell 7 中从仓库根目录运行。

1. 将 `build/windows/info.json` 的 `FileVersion`、`ProductVersion` 和 `termigo.exe.manifest` 的 `assemblyIdentity.version` 设为同一个 `X.Y.Z`。三个数字均为 0–65535，`fixed` 中两个版本设为 `X.Y.Z.0`。
2. 执行 `.\build.ps1 package`。版本不一致、回归失败或产物校验失败时停止，避免使用上一次构建的文件。
3. 只取 `bin` 中同一批次的四个文件，前缀为 `Termigo-X.Y.Z-windows-amd64-`。

| 后缀 | 用途 |
| --- | --- |
| `setup.exe` | 当前用户安装程序 |
| `portable.zip` | 内含 `Termigo/Termigo.exe` 及预置 `Termigo/data/`（含 `cores/`、`WebView2/`）目录结构，解压后双击即可使用 |
| `update.exe` | 供应用内更新使用，与主程序逐字节一致，最大 128 MiB |
| `SHA256SUMS.txt` | 三个文件的 SHA-256，下载后用 `Get-FileHash` 逐项比对 |

构建会调用 `build/windows/verify.ps1` 校验版本资源、更新文件和压缩包内容，并重新生成清单。核验下载文件时请保留原始清单。

## 验收

使用隔离的 Windows 用户、测试主机和临时凭据。退出时从托盘选「退出 Termigo」，关闭主窗口只会隐藏到托盘。

| 场景 | 操作与通过条件 |
| --- | --- |
| 桌面 | 在主副屏之间移动窗口，检查不同缩放下的顶栏、最小窗口、托盘定位。双击顶栏最大化再还原，最小化、关闭到托盘再恢复，窗口位置和会话保持正常。 |
| 安装 | 新装后检查开始菜单与卸载入口。覆盖安装后核对 EXE 摘要，确认配置保留。占用主程序时卸载应中止并保留入口与用户数据，退出后卸载默认不勾选删除用户数据（保留 `%APPDATA%\Termigo`），勾选后应一并清除数据目录。 |
| U 盘换机 | 在可写 U 盘完整解压，用电脑 A 保存测试密码、导入私钥并记录主机指纹。退出并安全弹出。电脑 B 从 U 盘运行，确认使用盘内 `data`，错误主密码解锁失败，正确密码能解锁并用两种凭据连接，指纹不丢失。退出后换回 A 复核。 |
| 便携版隔离 | 安装版保留在原位，将 ZIP 解压出的 `Termigo` 目录放到另一个可写目录。确认自带 `data`、`data/cores`、`data/WebView2`，直接启动和再次打开均使用目录内的 `data`，安装版仍用 `%APPDATA%\Termigo`；覆盖解压升级不清空已有配置。 |
| 更新 | 从较低版本分别用安装版、独立 EXE 和命令行指定的模式更新。核对重启版本、数据目录和凭据。篡改测试副本应在替换前被拒绝。锁定目标 EXE 应在重试后重启旧版，释放锁后重试。 |

跨卷回归可将 `TERMIGO_TEST_VOLUME` 指向另一块可写磁盘，运行 `go test -count=1 -tags=integration -run '^TestPortableHandoff$' -v ./internal/host`。它用新进程和独立配置目录验证凭据迁移，实机换盘单独验收。

## 发布与恢复

核对[发布说明草稿](releases/v0.1.0.md)和[验收记录](roadmap.md)。获准发布后，在 [GitHub Releases](https://github.com/kannafay/termigo/releases) 使用对应提交和 `vX.Y.Z` 标签，上传四个文件。公开稳定版发布后，匿名访问 [latest](https://api.github.com/repos/kannafay/termigo/releases/latest)，核对版本、更新文件名和 `digest` 的 `sha256:` 值，再从旧版做一次在线升级。

校验失败时保留当前程序，重新下载。替换失败时先退出占用文件的进程，再重试。若替换成功后新版无法启动，先备份数据目录，再用上一版安装程序覆盖安装或将上一版便携包解压到新目录并复制备份的 `data`。启动后核对主机和凭据，保留原备份直至确认可用。
