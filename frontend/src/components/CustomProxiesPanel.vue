<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef } from 'vue'
import { Check, Globe, LoaderCircle, Pencil, PlugZap, Plus, Trash2 } from 'lucide-vue-next'
import { message, type CustomProxy, type CustomProxyUpdate } from '../desktop'
import { t } from '../i18n'
import {
  deleteCustomProxy,
  globalProxy,
  latencyTone,
  saveCustomProxy,
  testCustomProxy,
} from '../proxy'
import { toast } from '../toast'
import EndpointFields from './EndpointFields.vue'
import AppDialog from './ui/AppDialog.vue'
import AppSelect from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import PasswordInput from './ui/PasswordInput.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{
  activeCustomId: string
  busy?: boolean
}>()
const emit = defineEmits<{
  select: [item: CustomProxy]
}>()

const customProxies = computed(() => globalProxy.value.customProxies ?? [])
const testingIds = ref<Set<string>>(new Set())
const latencies = shallowRef<Record<string, { ms: number; error?: string }>>({})

// Create / Edit dialog state
const dialogOpen = shallowRef(false)
const editingId = shallowRef('')
const name = shallowRef('')
const protocol = shallowRef<'http' | 'socks5'>('http')
const address = shallowRef('')
const port = shallowRef(8080)
const user = shallowRef('')
const hasPassword = shallowRef(false)
const password = shallowRef('')
const clearPassword = shallowRef(false)
const userInvalid = shallowRef(false)
const dialogSaving = shallowRef(false)
const dialogTesting = shallowRef(false)
const dialogError = shallowRef('')
const endpoint = useTemplateRef('endpoint')

const protocolOptions = [
  { value: 'http', label: 'HTTP' },
  { value: 'socks5', label: 'SOCKS5' },
] as const

// Delete confirmation state
const deletingItem = shallowRef<CustomProxy | undefined>()
const deletingView = computed<CustomProxy | undefined>((prev) => deletingItem.value ?? prev)
const deletingBusy = shallowRef(false)

const dialogBusy = computed(() => dialogSaving.value || dialogTesting.value)

function formatEndpoint(item: CustomProxy): string {
  const host = item.address.includes(':') ? `[${item.address}]` : item.address
  return item.port > 0 ? `${host}:${item.port}` : host
}

function latencyLabel(id: string): string {
  const rec = latencies.value[id]
  if (!rec) return t('测速')
  if (rec.ms < 0) return t('超时')
  return `${rec.ms} ms`
}

function latencyTooltip(id: string): string {
  return latencies.value[id]?.error || t('点击测速')
}

function openCreate() {
  editingId.value = ''
  name.value = ''
  protocol.value = 'http'
  address.value = ''
  port.value = 8080
  user.value = ''
  hasPassword.value = false
  password.value = ''
  clearPassword.value = false
  userInvalid.value = false
  dialogError.value = ''
  endpoint.value?.reset()
  dialogOpen.value = true
}

function openEdit(item: CustomProxy) {
  editingId.value = item.id
  name.value = item.name
  protocol.value = item.type === 'socks5' ? 'socks5' : 'http'
  address.value = item.address
  port.value = item.port
  user.value = item.user ?? ''
  hasPassword.value = !!item.hasPassword
  password.value = ''
  clearPassword.value = false
  userInvalid.value = false
  dialogError.value = ''
  endpoint.value?.reset()
  dialogOpen.value = true
}

function closeDialog() {
  if (dialogBusy.value) return
  dialogOpen.value = false
  dialogError.value = ''
}

function selectProtocol(next: string) {
  const target = next === 'socks5' ? 'socks5' : 'http'
  const prev = protocol.value
  if (prev === target) return
  protocol.value = target
  userInvalid.value = false
  dialogError.value = ''
  if (!port.value || port.value === (prev === 'http' ? 8080 : 1080)) {
    port.value = target === 'http' ? 8080 : 1080
  }
}

function validateDialog(): boolean {
  userInvalid.value = false
  dialogError.value = ''
  if (!endpoint.value?.validate()) return false
  const trimmedUser = user.value.trim()
  if (
    (protocol.value === 'http' && trimmedUser.includes(':')) ||
    new TextEncoder().encode(trimmedUser).length > 255 ||
    /\p{Cc}/u.test(trimmedUser)
  ) {
    userInvalid.value = true
    return false
  }
  return true
}

function buildDialogPayload(activate: boolean): CustomProxyUpdate {
  const passwordAction = password.value ? 'store' : clearPassword.value ? 'clear' : ''
  return {
    id: editingId.value || '',
    name: name.value.trim(),
    type: protocol.value,
    address: address.value.trim(),
    port: port.value || 0,
    user: user.value.trim(),
    passwordAction,
    password: password.value,
    activate,
  }
}

async function testDialog() {
  if (dialogBusy.value) return
  if (!validateDialog()) return
  dialogTesting.value = true
  try {
    const ms = await testCustomProxy(buildDialogPayload(false))
    toast.success(t('代理连接正常 · {0} ms', ms))
  } catch (e) {
    dialogError.value = message(e)
  } finally {
    dialogTesting.value = false
  }
}

async function submitDialog() {
  if (dialogBusy.value) return
  if (!validateDialog()) return
  const isCreate = !editingId.value
  dialogSaving.value = true
  try {
    await saveCustomProxy(buildDialogPayload(isCreate))
    dialogOpen.value = false
    toast.success(isCreate ? t('已添加并启用自定义代理') : t('自定义代理已保存'))
  } catch (e) {
    dialogError.value = message(e)
  } finally {
    dialogSaving.value = false
  }
}

async function testSaved(item: CustomProxy) {
  if (testingIds.value.has(item.id)) return
  const next = new Set(testingIds.value)
  next.add(item.id)
  testingIds.value = next
  try {
    const ms = await testCustomProxy({
      id: item.id,
      type: item.type,
      address: item.address,
      port: item.port,
      user: item.user ?? '',
    })
    latencies.value = { ...latencies.value, [item.id]: { ms } }
    toast.success(t('「{0}」延迟 {1} ms', item.name, ms))
  } catch (e) {
    const errText = message(e)
    latencies.value = { ...latencies.value, [item.id]: { ms: -1, error: errText } }
    toast.error(errText)
  } finally {
    const after = new Set(testingIds.value)
    after.delete(item.id)
    testingIds.value = after
  }
}

async function confirmDelete() {
  const item = deletingItem.value
  if (!item || deletingBusy.value) return
  deletingBusy.value = true
  try {
    await deleteCustomProxy(item.id)
    const nextLatencies = { ...latencies.value }
    delete nextLatencies[item.id]
    latencies.value = nextLatencies
    deletingItem.value = undefined
    toast.success(t('已删除自定义代理「{0}」', item.name))
  } catch (e) {
    toast.error(message(e))
  } finally {
    deletingBusy.value = false
  }
}

defineExpose({ openCreate })
</script>

<template>
  <section class="pref-section">
    <div class="section-head">
      <h3 class="section-title">
        {{ t('自定义代理') }}
        <span v-if="customProxies.length" class="section-count">· {{ customProxies.length }}</span>
      </h3>
      <button v-if="customProxies.length" type="button" class="head-action" :disabled="busy" @click="openCreate">
        <Plus :size="13" aria-hidden="true" />
        {{ t('添加代理') }}
      </button>
    </div>

    <div class="pref-card">
      <div v-if="!customProxies.length" class="empty-row">
        <p class="empty-copy">{{ t('支持添加多个 HTTP / SOCKS5 代理，一键切换并安全保存认证密码') }}</p>
        <button type="button" class="button compact-btn" :disabled="busy" @click="openCreate">
          <Plus :size="14" aria-hidden="true" />
          {{ t('添加代理') }}
        </button>
      </div>
      <ScrollArea v-else class="list-scroll" padding="0">
        <div class="proxy-list" role="list">
          <div
            v-for="item in customProxies"
            :key="item.id"
            class="proxy-row"
            :class="{ active: activeCustomId === item.id }"
            role="listitem"
          >
            <button
              type="button"
              class="proxy-main"
              :aria-pressed="activeCustomId === item.id"
              :disabled="busy"
              @click="emit('select', item)"
            >
              <span class="radio-mark" :class="{ checked: activeCustomId === item.id }" aria-hidden="true">
                <Check v-if="activeCustomId === item.id" :size="11" :stroke-width="2.6" />
              </span>
              <span class="proxy-copy">
                <span class="proxy-title-line">
                  <span class="proxy-name truncate">{{ item.name }}</span>
                  <span class="proto-tag">{{ item.type.toUpperCase() }}</span>
                </span>
                <span class="proxy-meta truncate">
                  {{ formatEndpoint(item) }}
                  <template v-if="item.user"> · {{ item.user }}</template>
                </span>
              </span>
            </button>
            <div class="row-actions">
              <AppTooltip :text="latencyTooltip(item.id)">
                <button
                  type="button"
                  class="latency-pill"
                  :data-tone="testingIds.has(item.id) ? 'testing' : latencyTone(latencies[item.id]?.ms)"
                  :disabled="testingIds.has(item.id)"
                  @click="testSaved(item)"
                >
                  <LoaderCircle v-if="testingIds.has(item.id)" :size="12" class="spin" aria-hidden="true" />
                  <span v-else>{{ latencyLabel(item.id) }}</span>
                </button>
              </AppTooltip>
              <AppTooltip :text="t('编辑')">
                <button
                  type="button"
                  class="icon-btn"
                  :aria-label="t('编辑')"
                  :disabled="busy || testingIds.has(item.id)"
                  @click="openEdit(item)"
                >
                  <Pencil :size="14" aria-hidden="true" />
                </button>
              </AppTooltip>
              <AppTooltip :text="t('删除')">
                <button
                  type="button"
                  class="icon-btn danger"
                  :aria-label="t('删除')"
                  :disabled="busy || testingIds.has(item.id)"
                  @click="deletingItem = item"
                >
                  <Trash2 :size="14" aria-hidden="true" />
                </button>
              </AppTooltip>
            </div>
          </div>
        </div>
      </ScrollArea>
    </div>

    <AppDialog
      :open="dialogOpen"
      :width="470"
      :title="editingId ? t('编辑自定义代理') : t('添加自定义代理')"
      :icon="Globe"
      :busy="dialogBusy"
      :error="dialogError"
      @close="closeDialog"
    >
      <form class="form" novalidate autocomplete="off" @submit.prevent="submitDialog">
        <label>
          {{ t('代理名称') }}
          <input
            v-model.trim="name"
            maxlength="80"
            spellcheck="false"
            data-autofocus
            :placeholder="t('可选，留空自动使用地址与端口')"
            @input="dialogError = ''"
          />
        </label>
        <div class="endpoint-row">
          <AppSelect
            :model-value="protocol"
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
              @input="userInvalid = false; dialogError = ''"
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
              @update:model-value="clearPassword = false; dialogError = ''"
            />
          </div>
        </div>
        <div class="dialog-footer">
          <button type="button" class="button" :disabled="dialogBusy" @click="testDialog">
            <PlugZap :size="14" aria-hidden="true" />
            {{ dialogTesting ? t('测试中…') : t('测试代理') }}
          </button>
          <div class="dialog-footer-right">
            <button type="button" class="button" :disabled="dialogBusy" @click="closeDialog">{{ t('取消') }}</button>
            <button type="submit" class="button primary" :disabled="dialogBusy">
              {{
                dialogSaving
                  ? t('保存中…')
                  : editingId
                    ? t('保存')
                    : t('保存并启用')
              }}
            </button>
          </div>
        </div>
      </form>
    </AppDialog>

    <ConfirmDialog
      :open="!!deletingItem"
      :title="t('删除自定义代理')"
      :description="
        deletingView
          ? t('删除自定义代理「{0}」？此操作无法撤销。', deletingView.name)
          : ''
      "
      :confirm-label="t('删除')"
      :busy="deletingBusy"
      @close="deletingItem = undefined"
      @confirm="confirmDelete"
    />
  </section>
</template>

<style scoped>
.pref-section {
  display: grid;
  gap: 6px;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-inline: 14px 4px;
}
.section-title {
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.section-count {
  font-variant-numeric: tabular-nums;
}
.head-action {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 8px;
  border-radius: 6px;
  color: var(--label);
  font-size: 12px;
  font-weight: 500;
}
.head-action:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.head-action:disabled {
  opacity: 0.45;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.empty-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
  min-height: 54px;
  padding: 12px 14px;
}
.empty-copy {
  margin: 0;
  flex: 1 1 220px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.45;
}
.compact-btn {
  height: 30px;
  padding-inline: 11px;
  gap: 6px;
  font-size: 12.5px;
  flex-shrink: 0;
}
.list-scroll {
  max-height: 270px;
}
.proxy-list {
  display: grid;
}
.proxy-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 14px 0 0;
}
.proxy-row:not(.active):hover {
  background: var(--hover);
}
.proxy-row.active {
  background: var(--accent-soft);
}
.proxy-row + .proxy-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.proxy-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 6px 9px 14px;
  text-align: left;
}
.radio-mark {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  border: 1.5px solid var(--border);
  color: var(--accent-ink);
}
.radio-mark.checked {
  border-color: var(--accent-fill);
  background: var(--accent-fill);
}
.proxy-copy {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
}
.proxy-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.proxy-name {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.3;
}
.proxy-row.active .proxy-name {
  color: var(--accent);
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
.proxy-meta {
  color: var(--muted);
  font-family: var(--mono);
  font-size: 11.5px;
  line-height: 1.35;
}
.row-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
}
.latency-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 56px;
  height: 26px;
  padding: 0 8px;
  border-radius: 6px;
  background: var(--hover);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}
.latency-pill:enabled:hover {
  background: var(--highlight);
  color: var(--ink);
}
.latency-pill[data-tone='good'] {
  color: var(--status-connected);
}
.latency-pill[data-tone='warn'] {
  color: var(--favorite);
}
.latency-pill[data-tone='bad'] {
  color: var(--error);
}
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  color: var(--muted);
}
.icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.icon-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.icon-btn:disabled {
  opacity: 0.45;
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
.dialog-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 4px;
}
.dialog-footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (max-width: 560px) {
  .endpoint-row,
  .auth-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
