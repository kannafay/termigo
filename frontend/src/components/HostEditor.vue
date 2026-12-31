<script setup lang="ts">
import { t } from '../i18n.ts'
import { nextTick, onBeforeUnmount, ref, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { ArrowLeftRight, CircleAlert, Folder, KeyRound, Network, Server, Star } from 'lucide-vue-next'
import { Hosts, message, type CredentialEdit, type Host } from '../desktop'
import { loadCredentialEncryption } from '../credentials'
import { normalizeStartupCommand, validateStartupCommand } from '../terminal/startup'
import EndpointFields from './EndpointFields.vue'
import HostAuth from './HostAuth.vue'
import HostForwards from './HostForwards.vue'
import HostProxy from './HostProxy.vue'
import VaultDialog from './VaultDialog.vue'
import AppCombobox from './ui/AppCombobox.vue'
import AppTabs from './ui/AppTabs.vue'
import HostIconPicker from './ui/HostIconPicker.vue'

const props = withDefaults(
  defineProps<{ open?: boolean; initial: Host; hosts: Host[]; busy: boolean; groups: string[]; error: string }>(),
  { open: true },
)
const emit = defineEmits<{ save: [host: Host, edit: CredentialEdit]; cancel: [] }>()
const userPattern = /^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,63}$/
let unmounted = false
onBeforeUnmount(() => {
  unmounted = true
})
const tabs = [
  { get label() { return t('基本信息') }, value: 'basic', icon: Server },
  { get label() { return t('身份验证') }, value: 'auth', icon: KeyRound },
  { get label() { return t('代理设置') }, value: 'proxy', icon: Network },
  { get label() { return t('端口转发') }, value: 'forwards', icon: ArrowLeftRight },
] as const
type Tab = (typeof tabs)[number]['value']
const active = shallowRef<Tab>('basic')
const generation = shallowRef(0)
const vault = shallowRef<{ create: boolean; opener: HTMLElement | null }>()
const vaultError = shallowRef('')
const checking = shallowRef(false)
const form = ref({ ...props.initial })
const pages = useTemplateRef('pages')
const failure = useTemplateRef('failure')
const authentication = useTemplateRef('authentication')
const proxy = useTemplateRef('proxy')
const forwards = useTemplateRef('forwards')
const endpoint = useTemplateRef('endpoint')
const userInvalid = shallowRef(false)
const startupIssue = shallowRef<'length' | 'control' | ''>('')
const errorId = useId()
const nameId = useId()
const startupErrorId = useId()

// A quick reopen can reuse the outgoing dialog. Start all four panels afresh.
watch(
  () => props.initial,
  (host) => {
    form.value = { ...host }
    generation.value++
    active.value = 'basic'
    vault.value = undefined
    vaultError.value = ''
    userInvalid.value = false
    startupIssue.value = ''
  },
)

watch(
  () => props.open,
  (open) => {
    if (!open) {
      vault.value = undefined
    }
  },
)

function showIssue(tab: Tab) {
  active.value = tab
  void pages.value?.focusInvalid()
}

watch(
  [() => props.error, vaultError],
  ([error, vaultIssue]) => {
    if (error && /私钥|口令|凭据|密码|private key|passphrase|credential|password/i.test(error)) active.value = 'auth'
    if (error || vaultIssue) failure.value?.focus()
  },
  { flush: 'post' },
)

function resumeSave() {
  vault.value = undefined
  void submit()
}

async function cancelVault() {
  const opener = vault.value?.opener
  vault.value = undefined
  await nextTick()
  opener?.focus({ preventScroll: true })
}

async function submit() {
  if (props.busy || checking.value || vault.value) return
  userInvalid.value = false
  startupIssue.value = ''
  vaultError.value = ''
  if (!endpoint.value?.validate()) return showIssue('basic')
  const trimmedUser = form.value.user.trim()
  form.value.user = trimmedUser
  if (!trimmedUser || !userPattern.test(trimmedUser)) {
    userInvalid.value = true
    return showIssue('basic')
  }
  const startupError = validateStartupCommand(form.value.startupCommand ?? '')
  if (startupError) {
    startupIssue.value = startupError
    return showIssue('basic')
  }
  const credentials = authentication.value?.prepare()
  if (!credentials) return showIssue('auth')
  const route = proxy.value?.prepare()
  if (!route) return showIssue('proxy')
  const rules = forwards.value?.prepare()
  if (!rules) return showIssue('forwards')
  const { edit, auth, identityFile, keyId, agentForward } = credentials
  const targetChanged =
    !!props.initial.hasSecret &&
    edit.action === '' &&
    auth === props.initial.auth &&
    (form.value.address.trim() !== props.initial.address ||
      form.value.port !== props.initial.port ||
      form.value.user.trim() !== props.initial.user)
  if (edit.action === 'store' || targetChanged) {
    const current = props.initial
    // Disabling the fieldset blurs the submitting control before the nested dialog opens.
    const opener = document.activeElement
    checking.value = true
    try {
      const encrypted = await loadCredentialEncryption()
      if (unmounted || !props.open || !authentication.value || current !== props.initial) return
      if (encrypted) {
        const state = await Hosts.VaultState()
        if (unmounted || !props.open || !authentication.value || current !== props.initial) return
        if (state !== 'open') {
          vault.value = { create: state === 'new', opener: opener instanceof HTMLElement ? opener : null }
          return
        }
      }
    } catch (e) {
      if (!unmounted && props.open) vaultError.value = message(e)
      return
    } finally {
      checking.value = false
    }
  }
  const group = form.value.group.trim()
  const startupCommand = normalizeStartupCommand(form.value.startupCommand ?? '')
  emit(
    'save',
    {
      ...form.value,
      ...route,
      startupCommand: startupCommand || undefined,
      forwards: rules.length ? rules : undefined,
      group: group === t('未分组') && !props.groups.includes(group) ? '' : group,
      icon: form.value.icon || undefined,
      color: form.value.color || undefined,
      auth,
      identityFile,
      keyId: keyId || undefined,
      agentForward: agentForward || undefined,
    },
    edit,
  )
}
</script>

<template>
  <form class="host-form" novalidate autocomplete="off" @submit.prevent="submit">
    <fieldset class="host-fields" :disabled="busy || checking">
      <AppTabs
        ref="pages"
        :key="generation"
        v-model="active"
        variant="rail"
        keep-mounted
        class="host-tabs"
        :items="tabs"
        :label="t('主机设置')"
      >
        <template #default="{ value }">
          <div v-if="value === 'basic'" class="section-stack">
            <div class="section-card form">
              <EndpointFields
                ref="endpoint"
                :label="t('主机地址')"
                v-model:address="form.address"
                v-model:port="form.port"
                autofocus
              />
              <div class="validated">
                <label>
                  {{ t('用户名') }}
                  <input
                    v-model.trim="form.user"
                    :placeholder="t('SSH 登录用户')"
                    maxlength="64"
                    required
                    pattern="[a-zA-Z0-9_][a-zA-Z0-9._\-]*"
                    spellcheck="false"
                    :aria-invalid="userInvalid"
                    :aria-describedby="userInvalid ? errorId : undefined"
                    @input="userInvalid = false"
                  />
                </label>
                <span v-if="userInvalid" :id="errorId" class="warning" role="alert">
                  {{ t('请输入有效的登录用户名') }}
                </span>
              </div>
              <div class="details">
                <div class="field">
                  <label :for="nameId">{{ t('名称') }}</label>
                  <div class="name-row">
                    <HostIconPicker v-model:icon="form.icon" v-model:color="form.color" />
                    <input
                      :id="nameId"
                      v-model.trim="form.name"
                      :placeholder="t('默认使用主机地址')"
                      maxlength="80"
                    />
                  </div>
                </div>
                <AppCombobox
                  v-model="form.group"
                  :label="t('分组')"
                  :placeholder="t('输入或选择分组')"
                  :empty-label="t('未分组')"
                  :icon="Folder"
                  :items="groups"
                  :maxlength="40"
                />
              </div>
            </div>
            <div class="section-card form">
              <div class="validated">
                <label>
                  {{ t('登录后自动执行命令') }}
                  <textarea
                    v-model="form.startupCommand"
                    class="startup-command"
                    rows="4"
                    spellcheck="false"
                    :placeholder="t('可选，连接成功后自动发送，例如：cd /srv/app')"
                    :aria-invalid="!!startupIssue"
                    :aria-describedby="startupIssue ? startupErrorId : undefined"
                    @input="startupIssue = ''"
                  />
                </label>
                <span v-if="startupIssue === 'length'" :id="startupErrorId" class="warning" role="alert">
                  {{ t('登录后自动执行命令不能超过 4096 字节') }}
                </span>
                <span v-else-if="startupIssue === 'control'" :id="startupErrorId" class="warning" role="alert">
                  {{ t('登录后自动执行命令包含无效控制字符') }}
                </span>
              </div>
            </div>
          </div>
          <HostAuth v-else-if="value === 'auth'" ref="authentication" :initial="initial" :open="open" />
          <HostProxy v-else-if="value === 'proxy'" ref="proxy" :initial="initial" :hosts="hosts" />
          <HostForwards v-else ref="forwards" :initial="initial.forwards" />
        </template>
      </AppTabs>
      <div v-if="vaultError || error" class="editor-error-row">
        <p ref="failure" tabindex="-1" role="alert" class="warning editor-warning">
          <CircleAlert :size="15" aria-hidden="true" />
          <span>{{ vaultError || error }}</span>
        </p>
      </div>
      <div class="editor-footer">
        <button
          type="button"
          class="text-action favorite"
          :aria-pressed="form.favorite"
          @click="form.favorite = !form.favorite"
        >
          <Star :size="15" :fill="form.favorite ? 'currentColor' : 'none'" />
          {{ form.favorite ? t('已收藏') : t('收藏') }}
        </button>
        <button type="button" class="button" @click="$emit('cancel')">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ busy ? t('保存中…') : t('保存') }}</button>
      </div>
    </fieldset>
  </form>
  <VaultDialog :open="open && !!vault" :create="vault?.create" @close="cancelVault" @unlocked="resumeSave" />
</template>

<style scoped>
.host-form {
  container-type: inline-size;
}
.host-form,
.host-fields {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.host-tabs {
  height: clamp(360px, calc(84vh - var(--titlebar-height) - 130px), 560px);
}
.section-stack {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}
.section-card {
  padding: 0;
}
.details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.name-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.startup-command {
  width: 100%;
  min-width: 0;
  min-height: 112px;
  padding: 8px 12px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  color: var(--ink);
  font: 12.5px/1.5 var(--mono);
  resize: vertical;
}
.startup-command:focus {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
  outline: none;
}
.startup-command[aria-invalid='true'] {
  border-color: var(--error);
}
.startup-command[aria-invalid='true']:focus {
  box-shadow: 0 0 0 1px var(--error);
}
.editor-error-row {
  flex: none;
  padding: 0 24px 4px calc(var(--dialog-rail-width, 172px) + 24px);
  background: linear-gradient(
    to right,
    var(--sidebar) var(--dialog-rail-width, 172px),
    var(--panel) var(--dialog-rail-width, 172px)
  );
}
.editor-warning {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 13px;
  line-height: 1.4;
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}
.editor-warning > svg {
  flex: none;
}
.editor-footer {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 24px 12px 10px;
  background: linear-gradient(
    to right,
    var(--sidebar) var(--dialog-rail-width, 172px),
    var(--panel) var(--dialog-rail-width, 172px)
  );
}
.favorite {
  margin-right: auto;
  width: calc(var(--dialog-rail-width, 172px) - 20px);
  height: 36px;
  padding: 0 12px;
  justify-content: flex-start;
  gap: 10px;
  border-radius: 8px;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--muted);
}
.favorite:enabled:hover {
  color: var(--ink);
  background: var(--hover);
}
.favorite[aria-pressed='true'] {
  color: var(--strong);
}
.favorite[aria-pressed='true'] > svg {
  color: var(--favorite);
}
@container (max-width: 560px) {
  .editor-error-row {
    padding: 0 var(--dialog-inset) 8px;
    background: var(--panel);
  }
  .editor-footer {
    padding-inline: var(--dialog-inset);
    background: var(--sidebar);
  }
  .favorite {
    width: auto;
  }
}
</style>
