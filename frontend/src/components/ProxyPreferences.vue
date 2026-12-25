<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onMounted, shallowRef, useTemplateRef } from 'vue'
import { Ban, Check, Globe, PlugZap, Shield } from 'lucide-vue-next'
import { message, type ProxyUpdate } from '../desktop'
import { globalProxy, loadGlobalProxy, saveGlobalProxy, testGlobalProxy } from '../proxy'
import { toast } from '../toast'
import EndpointFields from './EndpointFields.vue'
import AppSwitch from './ui/AppSwitch.vue'
import PasswordInput from './ui/PasswordInput.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const kind = shallowRef(globalProxy.value.type || '')
const address = shallowRef(globalProxy.value.address ?? '')
const port = shallowRef(globalProxy.value.port ?? 0)
const user = shallowRef(globalProxy.value.user ?? '')
const hasPassword = shallowRef(!!globalProxy.value.hasPassword)
const password = shallowRef('')
const clearPassword = shallowRef(false)
const applyApp = shallowRef(globalProxy.value.applyApp)
const applySsh = shallowRef(globalProxy.value.applySsh)
const bypassLocal = shallowRef(globalProxy.value.bypassLocal)
const endpoint = useTemplateRef('endpoint')
const userInvalid = shallowRef(false)
const saving = shallowRef(false)
const testing = shallowRef(false)

const modes = [
  { value: '', get label() { return t('关闭') }, icon: Ban },
  { value: 'http', label: 'HTTP', icon: Globe },
  { value: 'socks5', label: 'SOCKS5', icon: Shield },
] as const

function syncFromStore() {
  const cfg = globalProxy.value
  kind.value = cfg.type || ''
  address.value = cfg.address ?? ''
  port.value = cfg.port ?? 0
  user.value = cfg.user ?? ''
  hasPassword.value = !!cfg.hasPassword
  password.value = ''
  clearPassword.value = false
  applyApp.value = cfg.applyApp
  applySsh.value = cfg.applySsh
  bypassLocal.value = cfg.bypassLocal
}

onMounted(async () => {
  await loadGlobalProxy()
  syncFromStore()
})

const dirty = computed(() => {
  const cfg = globalProxy.value
  return (
    kind.value !== (cfg.type || '') ||
    address.value.trim() !== (cfg.address ?? '') ||
    port.value !== (cfg.port ?? 0) ||
    user.value.trim() !== (cfg.user ?? '') ||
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
    applyApp: applyApp.value,
    applySsh: applySsh.value,
    bypassLocal: bypassLocal.value,
    passwordAction,
    password: password.value,
  }
}

function validateFields(): boolean {
  userInvalid.value = false
  if (!kind.value) return true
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
  kind.value = next
  userInvalid.value = false
  endpoint.value?.reset()
  if (next === 'http' || next === 'socks5') {
    if (!port.value || port.value === (previous === 'http' ? 8080 : 1080)) {
      port.value = next === 'http' ? 8080 : 1080
    }
    return
  }
  if (previous !== '') {
    void persist(t('已关闭全局代理'))
  }
}

function onScopeChange() {
  if (!kind.value || (globalProxy.value.type === kind.value && !dirty.value)) {
    void persist()
    return
  }
  // If only scope toggles changed on an already-saved active proxy, save immediately.
  const cfg = globalProxy.value
  const endpointUnchanged =
    kind.value === (cfg.type || '') &&
    address.value.trim() === (cfg.address ?? '') &&
    port.value === (cfg.port ?? 0) &&
    user.value.trim() === (cfg.user ?? '') &&
    password.value === '' &&
    !clearPassword.value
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
</script>

<template>
  <form class="proxy-prefs" novalidate autocomplete="off" @submit.prevent="persist(t('代理设置已保存'))">
    <section class="pref-section">
      <h3>{{ t('全局代理') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('代理类型') }}</span>
          <SegmentedControl
            :model-value="kind"
            class="mode-control"
            :label="t('代理类型')"
            :items="modes"
            fit
            @update:model-value="selectMode"
          />
        </div>
        <div v-if="kind" class="proxy-fields form">
          <EndpointFields ref="endpoint" :label="t('代理地址')" v-model:address="address" v-model:port="port" />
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
        </div>
      </div>
    </section>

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
  </form>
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
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 48px;
  padding: 8px 14px;
}
.pref + .pref::before,
.pref + .proxy-fields::before {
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
.proxy-fields {
  position: relative;
  padding: 14px;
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
}
.scope-row {
  padding-block: 10px;
}
.scope-copy {
  display: grid;
  gap: 2px;
  min-width: 0;
}
.scope-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
@media (max-width: 560px) {
  .auth-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
