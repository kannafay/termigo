<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Ban, Check, ClipboardPaste, Globe, Monitor, PlugZap, Radio, RefreshCw } from 'lucide-vue-next'
import { message, type ProxyNode, type ProxyUpdate } from '../desktop'
import {
  findProxyNode,
  formatCoreLabel,
  formatProtocolLabel,
  formatSystemProxyEndpoint,
  globalProxy,
  loadGlobalProxy,
  loadProxyNodes,
  loadSystemProxy,
  proxyNodes,
  saveGlobalProxy,
  systemProxy,
  testGlobalProxy,
} from '../proxy'
import { toast } from '../toast'
import EndpointFields from './EndpointFields.vue'
import ProxyNodesPanel from './ProxyNodesPanel.vue'
import AppSelect from './ui/AppSelect.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import PasswordInput from './ui/PasswordInput.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const kind = shallowRef(globalProxy.value.type || '')
const lastManualProtocol = shallowRef<'http' | 'socks5'>(globalProxy.value.type === 'socks5' ? 'socks5' : 'http')
const address = shallowRef(globalProxy.value.address ?? '')
const port = shallowRef(globalProxy.value.port ?? 0)
const user = shallowRef(globalProxy.value.user ?? '')
const hasPassword = shallowRef(!!globalProxy.value.hasPassword)
const password = shallowRef('')
const clearPassword = shallowRef(false)
const nodeId = shallowRef(globalProxy.value.nodeId ?? '')
const core = shallowRef(globalProxy.value.core || '')
const applyApp = shallowRef(globalProxy.value.applyApp)
const applySsh = shallowRef(globalProxy.value.applySsh)
const bypassLocal = shallowRef(globalProxy.value.bypassLocal)
const endpoint = useTemplateRef('endpoint')
const nodesPanel = useTemplateRef('nodesPanel')
const userInvalid = shallowRef(false)
const saving = shallowRef(false)
const testing = shallowRef(false)
const refreshingSystem = shallowRef(false)

const modes = [
  { value: '', get label() { return t('关闭') }, icon: Ban },
  { value: 'system', get label() { return t('系统代理') }, icon: Monitor },
  { value: 'custom', get label() { return t('自定义') }, icon: Globe },
  { value: 'node', get label() { return t('代理节点') }, icon: Radio },
] as const

const protocolOptions = [
  { value: 'http', label: 'HTTP' },
  { value: 'socks5', label: 'SOCKS5' },
] as const

const coreModes = [
  { value: '', get label() { return t('自动') } },
  { value: 'xray', label: 'Xray' },
  { value: 'mihomo', label: 'mihomo' },
] as const

const mode = computed(() => (kind.value === 'http' || kind.value === 'socks5' ? 'custom' : kind.value))
const manualProtocol = computed(() => (kind.value === 'socks5' ? 'socks5' : 'http'))
const activeNode = computed(() => findProxyNode(nodeId.value))
const activeGlobalNodeId = computed(() => (kind.value === 'node' ? nodeId.value : ''))
const systemEndpoint = computed(() => formatSystemProxyEndpoint(systemProxy.value))

function syncFromStore() {
  const cfg = globalProxy.value
  kind.value = cfg.type || ''
  if (cfg.type === 'http' || cfg.type === 'socks5') {
    lastManualProtocol.value = cfg.type
  }
  address.value = cfg.address ?? ''
  port.value = cfg.port ?? 0
  user.value = cfg.user ?? ''
  hasPassword.value = !!cfg.hasPassword
  nodeId.value = cfg.nodeId ?? ''
  core.value = cfg.core || ''
  password.value = ''
  clearPassword.value = false
  applyApp.value = cfg.applyApp
  applySsh.value = cfg.applySsh
  bypassLocal.value = cfg.bypassLocal
}

onMounted(async () => {
  await Promise.all([loadGlobalProxy(), loadProxyNodes(), loadSystemProxy()])
  syncFromStore()
})

watch(globalProxy, () => {
  if (!saving.value) syncFromStore()
})

const dirty = computed(() => {
  const cfg = globalProxy.value
  return (
    kind.value !== (cfg.type || '') ||
    address.value.trim() !== (cfg.address ?? '') ||
    port.value !== (cfg.port ?? 0) ||
    user.value.trim() !== (cfg.user ?? '') ||
    nodeId.value !== (cfg.nodeId ?? '') ||
    core.value !== (cfg.core || '') ||
    password.value !== '' ||
    clearPassword.value ||
    applyApp.value !== cfg.applyApp ||
    applySsh.value !== cfg.applySsh ||
    bypassLocal.value !== cfg.bypassLocal
  )
})

function buildPayload(): ProxyUpdate {
  const passwordAction = password.value ? 'store' : clearPassword.value ? 'clear' : ''
  return {
    type: kind.value,
    address: address.value.trim(),
    port: port.value || 0,
    user: user.value.trim(),
    hasPassword: hasPassword.value,
    nodeId: nodeId.value,
    core: core.value,
    applyApp: applyApp.value,
    applySsh: applySsh.value,
    bypassLocal: bypassLocal.value,
    passwordAction,
    password: password.value,
  }
}

function validateFields(): boolean {
  userInvalid.value = false
  if (!kind.value || kind.value === 'system') return true
  if (kind.value === 'node') {
    if (!nodeId.value || !findProxyNode(nodeId.value)) {
      toast.error(t('请先选择一个代理节点'))
      return false
    }
    return true
  }
  if (!endpoint.value?.validate()) return false
  const trimmedUser = user.value.trim()
  if (
    (kind.value === 'http' && trimmedUser.includes(':')) ||
    new TextEncoder().encode(trimmedUser).length > 255 ||
    /\p{Cc}/u.test(trimmedUser)
  ) {
    userInvalid.value = true
    return false
  }
  return true
}

function selectMode(next: string) {
  const previous = kind.value
  userInvalid.value = false
  endpoint.value?.reset()
  if (next === 'custom') {
    if (previous === 'http' || previous === 'socks5') return
    const target = lastManualProtocol.value
    kind.value = target
    if (!port.value) {
      port.value = target === 'http' ? 8080 : 1080
    }
    return
  }
  kind.value = next
  if (next === 'system') {
    void loadSystemProxy()
    if (previous !== 'system') {
      void persist(t('已启用系统代理'))
    }
    return
  }
  if (next === 'node') {
    const chosen = findProxyNode(nodeId.value) ?? proxyNodes.value[0]
    if (chosen) {
      nodeId.value = chosen.id
      void persist(t('已启用全局节点：{0}', chosen.name))
    }
    return
  }
  if (previous !== '') {
    void persist(t('已关闭全局代理'))
  }
}

function selectProtocol(next: string) {
  const target = next === 'socks5' ? 'socks5' : 'http'
  const previous = kind.value
  if (previous === target) return
  kind.value = target
  lastManualProtocol.value = target
  userInvalid.value = false
  if (!port.value || port.value === (previous === 'http' ? 8080 : 1080)) {
    port.value = target === 'http' ? 8080 : 1080
  }
}

function activateNode(node: ProxyNode) {
  kind.value = 'node'
  nodeId.value = node.id
  void persist(t('已切换全局节点：{0}', node.name))
}

async function selectCore(next: string) {
  if (saving.value || next === core.value) return
  const prev = core.value
  core.value = next
  const label = next === 'xray' ? 'Xray' : next === 'mihomo' ? 'mihomo' : t('自动')
  const cfg = globalProxy.value
  saving.value = true
  try {
    await saveGlobalProxy({
      type: cfg.type || '',
      address: cfg.address ?? '',
      port: cfg.port ?? 0,
      user: cfg.user ?? '',
      hasPassword: !!cfg.hasPassword,
      nodeId: cfg.nodeId ?? '',
      core: next,
      applyApp: cfg.applyApp,
      applySsh: cfg.applySsh,
      bypassLocal: cfg.bypassLocal,
      passwordAction: '',
      password: '',
    })
    toast.success(t('已切换代理内核：{0}', label))
  } catch (e) {
    core.value = prev
    toast.error(message(e))
  } finally {
    saving.value = false
  }
}

async function refreshSystemProxy() {
  if (refreshingSystem.value) return
  refreshingSystem.value = true
  try {
    const info = await loadSystemProxy()
    const ep = formatSystemProxyEndpoint(info)
    if (ep) {
      toast.success(t('已检测到系统代理：{0}', ep))
    } else {
      toast.info(t('当前未检测到已启用的系统代理'))
    }
  } finally {
    refreshingSystem.value = false
  }
}

function onScopeChange() {
  if (!kind.value || (globalProxy.value.type === kind.value && !dirty.value)) {
    void persist()
    return
  }
  const cfg = globalProxy.value
  const endpointUnchanged =
    kind.value === (cfg.type || '') &&
    (kind.value === 'system'
      ? true
      : kind.value === 'node'
        ? nodeId.value === (cfg.nodeId ?? '') && !!activeNode.value
        : address.value.trim() === (cfg.address ?? '') &&
          port.value === (cfg.port ?? 0) &&
          user.value.trim() === (cfg.user ?? '') &&
          password.value === '' &&
          !clearPassword.value)
  if (endpointUnchanged) {
    void persist()
  }
}

async function persist(successToast?: string) {
  if (saving.value) return
  if (!validateFields()) return
  saving.value = true
  try {
    await saveGlobalProxy(buildPayload())
    syncFromStore()
    if (successToast) toast.success(successToast)
  } catch (e) {
    toast.error(message(e))
  } finally {
    saving.value = false
  }
}

async function test() {
  if (testing.value || saving.value) return
  if (!validateFields()) return
  testing.value = true
  try {
    const ms = await testGlobalProxy(buildPayload())
    toast.success(t('代理连接正常 · {0} ms', ms))
  } catch (e) {
    toast.error(message(e))
  } finally {
    testing.value = false
  }
}

function formatActiveEndpoint(node: ProxyNode): string {
  const host = node.server.includes(':') ? `[${node.server}]` : node.server
  return node.port > 0 ? `${host}:${node.port}` : host
}
</script>

<template>
  <div class="proxy-prefs">
    <section class="pref-section">
      <h3>{{ t('全局代理') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('代理类型') }}</span>
          <SegmentedControl
            :model-value="mode"
            class="mode-control"
            :label="t('代理类型')"
            :items="modes"
            fit
            @update:model-value="selectMode"
          />
        </div>
        <div v-if="kind === 'system'" class="active-node-row">
          <template v-if="systemEndpoint">
            <div class="active-node-info">
              <span class="active-dot" aria-hidden="true" />
              <div class="active-node-copy">
                <div class="active-node-title">
                  <span class="active-node-name truncate">{{ systemEndpoint }}</span>
                  <span class="proto-tag">{{ systemProxy.source === 'env' ? t('环境变量') : 'Windows' }}</span>
                </div>
                <span class="system-sub truncate">
                  {{
                    systemProxy.override
                      ? t('自动跟随系统代理及绕过规则')
                      : t('自动跟随当前系统代理设置')
                  }}
                </span>
              </div>
            </div>
            <div class="system-actions">
              <AppTooltip :text="t('重新检测系统代理')">
                <button
                  type="button"
                  class="icon-btn"
                  :aria-label="t('重新检测系统代理')"
                  :disabled="refreshingSystem || testing || saving"
                  @click="refreshSystemProxy"
                >
                  <RefreshCw :size="14" :class="{ spin: refreshingSystem }" aria-hidden="true" />
                </button>
              </AppTooltip>
              <button type="button" class="button compact-btn" :disabled="testing || saving" @click="test">
                <PlugZap :size="14" aria-hidden="true" />
                {{ testing ? t('测试中…') : t('测试代理') }}
              </button>
            </div>
          </template>
          <template v-else>
            <div class="active-node-info">
              <span class="active-dot inactive" aria-hidden="true" />
              <div class="active-node-copy">
                <span class="active-node-name">{{ t('当前未检测到已启用的系统代理') }}</span>
                <span class="system-sub">{{ t('在 Windows 设置或代理工具中开启后将自动生效，未开启时直连') }}</span>
              </div>
            </div>
            <button
              type="button"
              class="button compact-btn"
              :disabled="refreshingSystem || saving"
              @click="refreshSystemProxy"
            >
              <RefreshCw :size="14" :class="{ spin: refreshingSystem }" aria-hidden="true" />
              {{ t('重新检测') }}
            </button>
          </template>
        </div>
        <div v-else-if="kind === 'node'" class="active-node-row">
          <template v-if="activeNode">
            <div class="active-node-info">
              <span class="active-dot" aria-hidden="true" />
              <div class="active-node-copy">
                <div class="active-node-title">
                  <span class="active-node-name truncate">{{ activeNode.name }}</span>
                  <span class="proto-tag">{{ formatProtocolLabel(activeNode.protocol) }}</span>
                  <span v-if="activeNode.activeCore" class="core-tag" :data-core="activeNode.activeCore">
                    {{ formatCoreLabel(activeNode.activeCore) }}
                  </span>
                </div>
                <span class="active-node-meta truncate">{{ formatActiveEndpoint(activeNode) }}</span>
              </div>
            </div>
            <button type="button" class="button compact-btn" :disabled="testing || saving" @click="test">
              <PlugZap :size="14" aria-hidden="true" />
              {{ testing ? t('测试中…') : t('测试节点') }}
            </button>
          </template>
          <template v-else-if="!proxyNodes.length">
            <p class="empty-node-hint">{{ t('尚未导入代理节点，请先粘贴导入链接或添加订阅。') }}</p>
            <button type="button" class="button compact-btn" @click="nodesPanel?.openImport()">
              <ClipboardPaste :size="14" aria-hidden="true" />
              {{ t('粘贴导入') }}
            </button>
          </template>
          <p v-else class="empty-node-hint">{{ t('请在下方节点列表中点击一个节点启用。') }}</p>
        </div>
        <form
          v-else-if="kind"
          class="proxy-fields form"
          novalidate
          autocomplete="off"
          @submit.prevent="persist(t('代理设置已保存'))"
        >
          <div class="endpoint-row">
            <AppSelect
              :model-value="manualProtocol"
              :label="t('协议')"
              :items="protocolOptions"
              @update:model-value="selectProtocol"
            />
            <EndpointFields ref="endpoint" :label="t('代理地址')" v-model:address="address" v-model:port="port" />
          </div>
          <div class="auth-grid">
            <label>
              {{ t('代理用户名') }}
              <input
                v-model.trim="user"
                maxlength="255"
                spellcheck="false"
                :placeholder="t('无需认证时留空')"
                :aria-invalid="userInvalid"
                @input="userInvalid = false"
              />
              <span v-if="userInvalid" class="warning" role="alert">{{ t('请输入有效的代理用户名') }}</span>
            </label>
            <div class="field">
              <div class="pass-head">
                <span class="pass-label">{{ t('代理密码') }}</span>
                <button
                  v-if="hasPassword && !clearPassword && !password && user.trim()"
                  type="button"
                  class="clear-pass"
                  @click="clearPassword = true"
                >
                  {{ t('清除已保存') }}
                </button>
              </div>
              <PasswordInput
                v-model="password"
                autocomplete="new-password"
                :disabled="!user.trim()"
                :placeholder="
                  !user.trim()
                    ? t('填写用户名后可用')
                    : hasPassword && !clearPassword
                      ? t('已保存，留空保持不变')
                      : t('无需认证时留空')
                "
                @update:model-value="clearPassword = false"
              />
            </div>
          </div>
          <div class="proxy-actions">
            <button type="button" class="button compact-btn" :disabled="testing || saving" @click="test">
              <PlugZap :size="14" aria-hidden="true" />
              {{ testing ? t('测试中…') : t('测试代理') }}
            </button>
            <button type="submit" class="button primary compact-btn" :disabled="saving || !dirty">
              <Check :size="14" aria-hidden="true" />
              {{ saving ? t('保存中…') : t('保存设置') }}
            </button>
          </div>
        </form>
      </div>
    </section>

    <template v-if="kind === 'node'">
      <ProxyNodesPanel ref="nodesPanel" :active-node-id="activeGlobalNodeId" :busy="saving" @select="activateNode" />

      <section class="pref-section">
        <h3>{{ t('代理引擎') }}</h3>
        <div class="pref-card">
          <div class="pref scope-row">
            <div class="scope-copy">
              <span class="pref-label">{{ t('代理内核') }}</span>
              <p class="scope-hint">{{ t('自动模式：VLESS / VMess / Trojan 优先走 Xray，其余协议走 mihomo') }}</p>
            </div>
            <SegmentedControl
              :model-value="core"
              class="mode-control"
              :label="t('代理内核')"
              :items="coreModes"
              fit
              @update:model-value="selectCore"
            />
          </div>
        </div>
      </section>
    </template>

    <section class="pref-section">
      <h3>{{ t('作用范围') }}</h3>
      <div class="pref-card">
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('应用网络') }}</span>
            <p class="scope-hint">{{ t('检查更新与下载更新时使用全局代理') }}</p>
          </div>
          <AppSwitch v-model="applyApp" :aria-label="t('应用网络')" @update:model-value="onScopeChange" />
        </div>
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('SSH 与 SFTP 连接') }}</span>
            <p class="scope-hint">{{ t('所有主机默认跟随全局代理，也可在单个主机中单独修改') }}</p>
          </div>
          <AppSwitch v-model="applySsh" :aria-label="t('SSH 与 SFTP 连接')" @update:model-value="onScopeChange" />
        </div>
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('本机与局域网直连') }}</span>
            <p class="scope-hint">{{ t('自动跳过 localhost、127.0.0.1 及常见内网网段') }}</p>
          </div>
          <AppSwitch v-model="bypassLocal" :aria-label="t('本机与局域网直连')" @update:model-value="onScopeChange" />
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.proxy-prefs {
  display: grid;
  align-content: start;
  gap: 18px;
}
.pref-section {
  display: grid;
  gap: 6px;
}
.pref-section h3 {
  padding-inline: 14px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.pref {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  min-height: 48px;
  padding: 8px 14px;
}
.pref + .pref::before,
.pref + .proxy-fields::before,
.pref + .active-node-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.pref-label {
  color: var(--ink);
  font-size: 13.5px;
  line-height: 1.3;
}
.mode-control {
  width: auto;
  max-width: 100%;
  flex: none;
}
.active-node-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 52px;
  padding: 10px 14px;
}
.active-node-info {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}
.active-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--status-connected);
}
.active-dot.inactive {
  background: var(--muted);
}
.system-sub {
  color: var(--muted);
  font-size: 12px;
  line-height: 1.4;
}
.system-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
}
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 7px;
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  color: var(--label);
}
.icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.icon-btn:disabled {
  opacity: 0.45;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.active-node-copy {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.active-node-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.active-node-name {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.3;
}
.proto-tag {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--label);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1.4;
}
.core-tag {
  flex: none;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1.4;
}
.core-tag[data-core='xray'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.active-node-meta {
  color: var(--muted);
  font-family: var(--mono);
  font-size: 11.5px;
  line-height: 1.35;
}
.empty-node-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.45;
}
.proxy-fields {
  position: relative;
  padding: 14px;
}
.endpoint-row {
  display: grid;
  grid-template-columns: 118px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
.auth-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.pass-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 20px;
}
.pass-label {
  color: var(--label);
  font-size: 13px;
  line-height: 20px;
}
.clear-pass {
  font-size: 12px;
  color: var(--muted);
  border-radius: 5px;
  padding: 0 5px;
  height: 20px;
}
.clear-pass:hover {
  color: var(--error);
  background: var(--danger-soft);
}
.proxy-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 2px;
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  gap: 6px;
  font-size: 13px;
  flex-shrink: 0;
}
.scope-row {
  padding-block: 10px;
}
.scope-copy {
  display: grid;
  gap: 2px;
  flex: 1 1 200px;
  min-width: 0;
}
.scope-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
@media (max-width: 560px) {
  .endpoint-row,
  .auth-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
