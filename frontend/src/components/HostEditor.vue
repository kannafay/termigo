<script setup lang="ts">
import { reactive, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { ArrowLeftRight, Folder, Network, Star } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import { Hosts, message, type CredentialEdit, type Host } from '../desktop'
import HostAuth from './HostAuth.vue'
import ForwardDialog from './ForwardDialog.vue'
import ProxyDialog from './ProxyDialog.vue'
import VaultDialog from './VaultDialog.vue'
import AppCombobox from './ui/AppCombobox.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ initial: Host; hosts: Host[]; busy: boolean; groups: string[] }>()
const emit = defineEmits<{ save: [host: Host, edit: CredentialEdit]; cancel: [] }>()
function draft(host: Host) {
  return {
    ...host,
    proxy: host.proxy,
    forwards: host.forwards,
    jumpId: host.jumpId ?? '',
    auth: host.auth || 'auto',
    identityFile: host.identityFile ?? '',
    hasSecret: !!host.hasSecret,
    keyFingerprint: host.keyFingerprint ?? '',
  }
}
const vault = shallowRef('')
const proxyOpen = shallowRef(false)
const forwardOpen = shallowRef(false)
const vaultError = shallowRef('')
const checking = shallowRef(false)
const form = reactive(draft(props.initial))
const authentication = useTemplateRef('authentication')
const endpoint = useTemplateRef('endpoint')
const user = useTemplateRef('user')
const userInvalid = shallowRef(false)
const errorId = useId()

// A fresh draft can arrive while the previous dialog is still closing.
watch(
  () => props.initial,
  (host) => {
    Object.assign(form, draft(host))
    proxyOpen.value = false
    forwardOpen.value = false
    vault.value = vaultError.value = ''
    userInvalid.value = false
    endpoint.value?.reset()
  },
)

function resumeSave() {
  vault.value = ''
  void submit()
}

async function submit() {
  if (props.busy || checking.value || vault.value) return
  userInvalid.value = false
  if (!endpoint.value?.validate()) return
  if (!form.user || !user.value?.validity.valid) {
    userInvalid.value = true
    user.value?.focus()
  } else {
    const edit = authentication.value?.prepare()
    if (!edit) return
    if (edit.action === 'store') {
      const current = props.initial
      checking.value = true
      vaultError.value = ''
      try {
        const state = await Hosts.VaultState()
        if (!authentication.value || current !== props.initial) return
        if (state !== 'open') {
          vault.value = state
          return
        }
      } catch (e) {
        vaultError.value = message(e)
        return
      } finally {
        checking.value = false
      }
    }
    emit(
      'save',
      {
        ...form,
        group: form.group.trim() === '未分组' && !props.groups.includes('未分组') ? '' : form.group.trim(),
        auth: form.auth === 'auto' ? '' : form.auth,
        identityFile: form.auth === 'key' && (!form.hasSecret || edit.action) ? form.identityFile : '',
      },
      edit,
    )
  }
}
</script>

<template>
  <form novalidate autocomplete="off" @submit.prevent="submit">
    <fieldset class="form" :disabled="busy || checking">
      <EndpointFields
        ref="endpoint"
        label="主机地址"
        v-model:address="form.address"
        v-model:port="form.port"
        autofocus
      />
      <div class="username validated">
        <label>
          用户名
          <input
            ref="user"
            v-model.trim="form.user"
            placeholder="SSH 登录用户"
            maxlength="64"
            required
            pattern="[a-zA-Z0-9_][a-zA-Z0-9._\-]*"
            spellcheck="false"
            :aria-invalid="userInvalid"
            :aria-describedby="userInvalid ? errorId : undefined"
            @input="userInvalid = false"
          />
        </label>
        <span v-if="userInvalid" :id="errorId" class="warning" role="alert">请输入有效的登录用户名</span>
      </div>
      <HostAuth
        ref="authentication"
        :initial="initial"
        v-model:auth="form.auth"
        v-model:identity-file="form.identityFile"
      />
      <span v-if="vaultError" role="alert" class="warning">{{ vaultError }}</span>
      <div class="details">
        <label>
          名称
          <input v-model.trim="form.name" placeholder="默认使用主机地址" maxlength="80" />
        </label>
        <AppCombobox
          v-model="form.group"
          label="分组"
          placeholder="输入或选择分组"
          empty-label="未分组"
          :icon="Folder"
          :items="groups"
          :maxlength="40"
        />
      </div>
      <div class="actions">
        <AppTooltip :text="form.favorite ? '取消收藏' : '收藏'">
          <button
            type="button"
            class="icon-btn favorite"
            aria-label="收藏"
            :aria-pressed="form.favorite"
            @click="form.favorite = !form.favorite"
          >
            <Star :fill="form.favorite ? 'currentColor' : 'none'" />
          </button>
        </AppTooltip>
        <button
          type="button"
          class="option"
          :class="{ configured: form.proxy || form.jumpId }"
          aria-haspopup="dialog"
          @click="proxyOpen = true"
        >
          <Network :size="16" aria-hidden="true" />
          {{ form.jumpId ? '跳板机' : form.proxy ? form.proxy.type.toUpperCase() + ' 代理' : '代理设置' }}
        </button>
        <button
          type="button"
          class="option forwarding"
          :class="{ configured: form.forwards?.some((rule) => !rule.disabled) }"
          aria-haspopup="dialog"
          @click="forwardOpen = true"
        >
          <ArrowLeftRight :size="16" aria-hidden="true" />
          端口转发
        </button>
        <button type="button" class="button" @click="$emit('cancel')">取消</button>
        <button class="button primary" type="submit">{{ busy ? '保存中…' : '保存' }}</button>
      </div>
    </fieldset>
  </form>
  <ForwardDialog v-model:open="forwardOpen" v-model="form.forwards" />
  <ProxyDialog
    v-model:open="proxyOpen"
    v-model:proxy="form.proxy"
    v-model:jump-id="form.jumpId"
    :host-id="initial.id"
    :hosts="hosts"
  />
  <VaultDialog v-if="vault" :create="vault === 'new'" @close="vault = ''" @unlocked="resumeSave" />
</template>

<style scoped>
.details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.actions {
  gap: 4px;
}
.actions .primary {
  margin-left: 4px;
  padding-inline: 8px;
}
.option {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 13px;
  border-radius: 6px;
  height: var(--control-height);
  padding-inline: 4px;
  white-space: nowrap;
}
.forwarding {
  margin-right: auto;
}
.configured {
  color: var(--accent);
}
.option:enabled:hover {
  background: var(--hover);
}
.favorite[aria-pressed='true'] {
  color: var(--favorite);
}
@media (max-height: 540px) {
  .form {
    grid-template-columns: minmax(0, 1fr) 122px;
    column-gap: 12px;
  }
  .form > :not(.endpoint, .username) {
    grid-column: 1 / -1;
  }
  .endpoint {
    --port-width: 80px;
  }
  .username {
    min-width: 0;
  }
  .username .warning {
    left: auto;
    right: 0;
    white-space: nowrap;
  }
}
</style>
