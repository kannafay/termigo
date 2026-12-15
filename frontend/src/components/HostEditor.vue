<script setup lang="ts">
import { reactive, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Network, Star } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import { Hosts, message, type CredentialEdit, type Host } from '../desktop'
import HostAuth from './HostAuth.vue'
import ProxyDialog from './ProxyDialog.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ initial: Host; hosts: Host[]; busy: boolean; groups: string[] }>()
const emit = defineEmits<{ save: [host: Host, edit: CredentialEdit]; cancel: [] }>()
function draft(host: Host) {
  return {
    ...host,
    proxy: host.proxy,
    jumpId: host.jumpId ?? '',
    auth: host.auth || 'auto',
    identityFile: host.identityFile ?? '',
    hasSecret: !!host.hasSecret,
    keyFingerprint: host.keyFingerprint ?? '',
  }
}
const vault = shallowRef('')
const proxyOpen = shallowRef(false)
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
      <div class="username">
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
        <label>
          分组
          <input v-model.trim="form.group" list="groups" placeholder="输入或选择分组" maxlength="40" />
        </label>
      </div>
      <datalist id="groups"><option v-for="g in groups" :key="g" :value="g" /></datalist>
      <div class="actions">
        <button
          type="button"
          class="option favorite"
          :aria-pressed="form.favorite"
          @click="form.favorite = !form.favorite"
        >
          <Star :fill="form.favorite ? 'currentColor' : 'none'" />
          收藏
        </button>
        <button
          type="button"
          class="option proxy"
          :class="{ configured: form.proxy || form.jumpId }"
          aria-haspopup="dialog"
          @click="proxyOpen = true"
        >
          <Network :size="16" aria-hidden="true" />
          {{ form.jumpId ? '跳板机' : form.proxy ? form.proxy.type.toUpperCase() + ' 代理' : '代理设置' }}
        </button>
        <button type="button" class="button" @click="$emit('cancel')">取消</button>
        <button class="button primary" type="submit">{{ busy ? '保存中…' : '保存' }}</button>
      </div>
    </fieldset>
  </form>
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
.form {
  display: grid;
  min-width: 0;
  gap: 16px;
}
.details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.username {
  position: relative;
}
.username .warning {
  position: absolute;
  top: 100%;
  left: 0;
  font-size: 12px;
  line-height: 16px;
}
.option {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--muted);
  border-radius: 6px;
  padding: 6px;
}
.favorite {
  margin-left: -6px;
}
.proxy {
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
.actions {
  margin-top: 2px;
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
  .actions {
    margin-top: 0;
    padding-top: 10px;
  }
  .form label {
    gap: 3px;
  }
}
</style>
