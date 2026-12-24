<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, ref, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { ArrowLeftRight, Folder, KeyRound, Network, Server, Star } from 'lucide-vue-next'
import { Hosts, message, type CredentialEdit, type Host } from '../desktop'
import { normalizeStartupCommand, validateStartupCommand } from '../terminal/startup'
import EndpointFields from './EndpointFields.vue'
import HostAuth from './HostAuth.vue'
import HostForwards from './HostForwards.vue'
import HostProxy from './HostProxy.vue'
import VaultDialog from './VaultDialog.vue'
import AppCombobox from './ui/AppCombobox.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ initial: Host; hosts: Host[]; busy: boolean; groups: string[]; error: string }>()
const emit = defineEmits<{ save: [host: Host, edit: CredentialEdit]; cancel: [] }>()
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
const nav = useTemplateRef('nav')
const panelBody = useTemplateRef('panelBody')
const failure = useTemplateRef('failure')
const authentication = useTemplateRef('authentication')
const proxy = useTemplateRef('proxy')
const forwards = useTemplateRef('forwards')
const endpoint = useTemplateRef('endpoint')
const user = useTemplateRef('user')
const userInvalid = shallowRef(false)
const startupIssue = shallowRef<'length' | 'control' | ''>('')
const errorId = useId()
const startupErrorId = useId()
const currentTab = computed(() => tabs.find((item) => item.value === active.value) ?? tabs[0])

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

async function showIssue(tab: Tab) {
  active.value = tab
  await nextTick()
  const panel = panelBody.value?.querySelector<HTMLElement>(`[data-panel="${tab}"]`)
  const target = panel?.querySelector<HTMLElement>('[aria-invalid="true"], :invalid')
  target?.focus()
}

function onNavKeydown(event: KeyboardEvent, index: number) {
  let next = -1
  if (event.key === 'ArrowDown' || event.key === 'ArrowRight') next = (index + 1) % tabs.length
  else if (event.key === 'ArrowUp' || event.key === 'ArrowLeft') next = (index - 1 + tabs.length) % tabs.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = tabs.length - 1
  if (next < 0) return
  event.preventDefault()
  active.value = tabs[next]!.value
  nav.value?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus({ preventScroll: true })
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
  if (!form.value.user || !user.value?.validity.valid) {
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
  const { edit, auth, identityFile, agentForward } = credentials
  if (edit.action === 'store') {
    const current = props.initial
    // Disabling the fieldset blurs the submitting control before the nested dialog opens.
    const opener = document.activeElement
    checking.value = true
    try {
      const state = await Hosts.VaultState()
      if (!authentication.value || current !== props.initial) return
      if (state !== 'open') {
        vault.value = { create: state === 'new', opener: opener instanceof HTMLElement ? opener : null }
        return
      }
    } catch (e) {
      vaultError.value = message(e)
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
      auth,
      identityFile,
      agentForward: agentForward || undefined,
    },
    edit,
  )
}
</script>

<template>
  <form class="host-form" novalidate autocomplete="off" @submit.prevent="submit">
    <fieldset class="host-fields" :disabled="busy || checking">
      <div class="host-layout">
        <nav ref="nav" class="host-nav" role="tablist" aria-orientation="vertical" :aria-label="t('主机设置')">
          <button
            v-for="(item, index) in tabs"
            :key="item.value"
            type="button"
            role="tab"
            class="nav-item"
            :aria-selected="active === item.value"
            :tabindex="active === item.value ? 0 : -1"
            @click="active = item.value"
            @keydown="onNavKeydown($event, index)"
          >
            <component :is="item.icon" :size="16" aria-hidden="true" />
            <span>{{ item.label }}</span>
          </button>
        </nav>
        <div class="host-content" role="tabpanel" :aria-label="currentTab.label">
          <ScrollArea class="host-scroll" fade padding="20px 24px 24px">
            <div ref="panelBody" :key="generation">
              <div v-show="active === 'basic'" data-panel="basic" class="section-stack">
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
                        ref="user"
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
                    <label>
                      {{ t('名称') }}
                      <input v-model.trim="form.name" :placeholder="t('默认使用主机地址')" maxlength="80" />
                    </label>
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
                        rows="2"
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
              <div v-show="active === 'auth'" data-panel="auth">
                <HostAuth ref="authentication" :initial="initial" />
              </div>
              <div v-show="active === 'proxy'" data-panel="proxy">
                <HostProxy ref="proxy" :initial="initial" :hosts="hosts" />
              </div>
              <div v-show="active === 'forwards'" data-panel="forwards">
                <HostForwards ref="forwards" :initial="initial.forwards" />
              </div>
            </div>
          </ScrollArea>
        </div>
      </div>
      <p ref="failure" v-if="vaultError || error" tabindex="-1" role="alert" class="warning editor-warning">
        {{ vaultError || error }}
      </p>
      <div class="editor-footer">
        <AppTooltip :text="form.favorite ? t('取消收藏') : t('收藏')" side="top">
          <button
            type="button"
            class="icon-btn favorite"
            :aria-label="t('收藏')"
            :aria-pressed="form.favorite"
            @click="form.favorite = !form.favorite"
          >
            <Star :fill="form.favorite ? 'currentColor' : 'none'" />
          </button>
        </AppTooltip>
        <button type="button" class="button" @click="$emit('cancel')">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ busy ? t('保存中…') : t('保存') }}</button>
      </div>
    </fieldset>
  </form>
  <VaultDialog :open="!!vault" :create="vault?.create" @close="cancelVault" @unlocked="resumeSave" />
</template>

<style scoped>
.host-form,
.host-fields {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.host-layout {
  container-type: inline-size;
  display: flex;
  height: clamp(300px, calc(84vh - var(--titlebar-height) - 130px), 468px);
  min-height: 0;
}
.host-nav {
  flex: none;
  width: 168px;
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 12px 10px;
  background: color-mix(in srgb, var(--sidebar) 76%, transparent);
  border-right: 1px solid var(--separator);
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 12px;
  border-radius: 8px;
  font-size: 13.5px;
  line-height: 1.2;
  color: var(--muted);
  text-align: left;
  white-space: nowrap;
}
.nav-item:hover {
  color: var(--ink);
  background: var(--hover);
}
.nav-item[aria-selected='true'] {
  color: var(--strong);
  font-weight: 500;
  background: var(--accent-soft);
}
.nav-item[aria-selected='true'] :deep(svg) {
  color: var(--accent);
}
.host-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.host-scroll {
  flex: 1;
  min-height: 0;
}
.host-scroll :deep(.scroll-content) {
  align-content: start;
}
.section-stack {
  display: grid;
  gap: 14px;
}
.section-card {
  padding: 16px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.startup-command {
  width: 100%;
  min-width: 0;
  min-height: 64px;
  max-height: 124px;
  padding: 8px 12px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  color: var(--ink);
  font: 12.5px/1.5 var(--mono);
  resize: vertical;
}
.startup-command:enabled:hover:not(:focus, [aria-invalid='true']) {
  border-color: color-mix(in srgb, var(--input-border) 70%, var(--muted));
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
.editor-warning {
  margin: 0;
  padding: 10px var(--dialog-inset);
  border-top: 1px solid var(--separator);
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}
.editor-footer {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px var(--dialog-inset);
  border-top: 1px solid var(--separator);
  background: color-mix(in srgb, var(--sidebar) 46%, transparent);
}
.favorite {
  margin-right: auto;
}
.favorite[aria-pressed='true'] {
  color: var(--favorite);
}
@container (max-width: 560px) {
  .host-layout {
    flex-direction: column;
  }
  .host-nav {
    width: auto;
    flex-direction: row;
    overflow-x: auto;
    padding: 8px 12px;
    border-right: 0;
    border-bottom: 1px solid var(--separator);
  }
  .nav-item {
    height: 32px;
    padding: 0 10px;
    font-size: 13px;
  }
}
</style>
