import { computed, shallowRef } from 'vue'
import { english } from './en.ts'
import { language, t, type Message } from './i18n.ts'

// Only recognize complete messages emitted by Termigo. Captured host and file
// names stay literal. Only the final wrapped error (%w) is another message.
const patterns: [RegExp, Message, ('cause' | 'side')?][] = [
  [/^检查便携模式失败: (.+)$/s, '检查便携模式失败: {0}', 'cause'],
  [/^无法创建数据目录: (.+)$/s, '无法创建数据目录: {0}', 'cause'],
  [/^无法监听(本地|远程)端口 (\d+)，请检查端口占用和转发权限$/s, '无法监听{0}端口 {1}，请检查端口占用和转发权限', 'side'],
  [/^第 (\d+) 条转发规则的方向无效$/s, '第 {0} 条转发规则的方向无效'],
  [/^第 (\d+) 条转发规则的端口须在 1 到 65535 之间$/s, '第 {0} 条转发规则的端口须在 1 到 65535 之间'],
  [/^第 (\d+) 条转发规则的目标地址无效$/s, '第 {0} 条转发规则的目标地址无效'],
  [/^第 (\d+) 条转发规则的监听端口 (\d+) 已被使用$/s, '第 {0} 条转发规则的监听端口 {1} 已被使用'],
  [/^HTTP 代理拒绝连接 \((\d+)\)$/s, 'HTTP 代理拒绝连接 ({0})'],
  [/^hosts\.json 中第 (\d+) 条主机无效，原文件已保留$/s, 'hosts.json 中第 {0} 条主机无效，原文件已保留'],
  [/^「(.+)」正在使用这台跳板机，请先更改它的连接设置$/s, '「{0}」正在使用这台跳板机，请先更改它的连接设置'],
  [/^无法读取跳板机：(.+)$/s, '无法读取跳板机：{0}', 'cause'],
  [/^跳板机连接失败：(.+)$/s, '跳板机连接失败：{0}', 'cause'],
  [/^启动终端失败: (.+)$/s, '启动终端失败: {0}', 'cause'],
  [/^无法创建日志文件: (.+)$/s, '无法创建日志文件: {0}', 'cause'],
  [/^无法写入日志文件: (.+)$/s, '无法写入日志文件: {0}', 'cause'],
  [/^配置中的第 (\d+) 台主机无效$/s, '配置中的第 {0} 台主机无效'],
  [/^无法读取源文件，(.+)$/s, '无法读取源文件，{0}', 'cause'],
  [/^不支持传输链接或特殊文件「(.+)」$/s, '不支持传输链接或特殊文件「{0}」'],
  [/^传输「(.+)」失败，(.+)$/s, '传输「{0}」失败，{1}', 'cause'],
  [/^无法复制目录「(.+)」，(.+)$/s, '无法复制目录「{0}」，{1}', 'cause'],
  [/^删除「(.+)」失败。(.+)$/s, '删除「{0}」失败。{1}', 'cause'],
  [/^已删除 (\d+) 项，删除「(.+)」失败。(.+)$/s, '已删除 {0} 项，删除「{1}」失败。{2}', 'cause'],
  [/^文件操作失败，(.+)$/s, '文件操作失败，{0}', 'cause'],
  [/^无法读取「(.+)」，(.+)$/s, '无法读取「{0}」，{1}', 'cause'],
  [/^无法检查目标文件，(.+)$/s, '无法检查目标文件，{0}', 'cause'],
  [/^无法保留原文件权限，(.+)$/s, '无法保留原文件权限，{0}', 'cause'],
  [/^无法替换远程文件，(.+)$/s, '无法替换远程文件，{0}', 'cause'],
  [/^无法保留文件所有者和所属组，(.+)$/s, '无法保留文件所有者和所属组，{0}', 'cause'],
  [/^无法保留文件权限，(.+)$/s, '无法保留文件权限，{0}', 'cause'],
  [/^Windows 不支持文件名「(.+)」$/s, 'Windows 不支持文件名「{0}」'],
  [/^无法确认保存后的权限，(.+)$/s, '无法确认保存后的权限，{0}', 'cause'],
  [/^服务器未应用指定权限，当前权限为 (.+)$/s, '服务器未应用指定权限，当前权限为 {0}'],
  [/^订阅拉取失败 \(HTTP (\d+)\)$/s, '订阅拉取失败 (HTTP {0})'],
  [/^代理节点总数不能超过 (\d+) 个$/s, '代理节点总数不能超过 {0} 个'],
  [/^检查内核更新失败 \(HTTP (\d+)\)$/s, '检查内核更新失败 (HTTP {0})'],
  [/^未找到内核版本 (.+) \(HTTP (\d+)\)$/s, '未找到内核版本 {0} (HTTP {1})'],
  [/^下载内核安装包失败 \(HTTP (\d+)\)$/s, '下载内核安装包失败 (HTTP {0})'],
  [/^代理节点配置无效: (.+)$/s, '代理节点配置无效: {0}', 'cause'],
  [/^Xray 节点配置无效: (.+)$/s, 'Xray 节点配置无效: {0}', 'cause'],
  [/^监听端口 (\d+) 已被当前会话使用$/s, '监听端口 {0} 已被当前会话使用'],
  [/^监听(本地|远程)端口 (\d+) 已中断$/s, '监听{0}端口 {1} 已中断', 'side'],
  [/^keys\.json 中第 (\d+) 条密钥无效，原文件已保留$/s, 'keys.json 中第 {0} 条密钥无效，原文件已保留'],
  [/^「(.+)」正在使用此密钥，请先更改该主机的认证方式$/s, '「{0}」正在使用此密钥，请先更改该主机的认证方式'],
]

function translate(raw: string, depth = 0): string {
  if (language.value !== 'en' || depth > 5) return raw
  if (Object.hasOwn(english, raw)) return t(raw as Message)
  for (const [pattern, key, kind] of patterns) {
    const match = raw.match(pattern)
    if (!match) continue
    const args = match.slice(1)
    if (kind === 'cause') args[args.length - 1] = translate(args[args.length - 1]!, depth + 1)
    if (kind === 'side') args[0] = args[0] === '本地' ? 'local' : 'remote'
    return t(key, ...args)
  }
  return raw
}

// Keep the original diagnostic in state so a language switch can render it again.
export function rawMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

export function message(error: unknown): string {
  return translate(rawMessage(error))
}

export function fail(reason: Message): never {
  throw new Error(reason)
}

// Store only the original text, never the thrown object or a translated snapshot.
export function useErrorMessage() {
  const raw = shallowRef('')
  return computed({
    get: () => raw.value && message(raw.value),
    set(error: unknown) {
      raw.value = rawMessage(error)
    },
  })
}
