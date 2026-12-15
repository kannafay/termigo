<script setup lang="ts">
import { reactive, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Star } from 'lucide-vue-next'
import { validHostAddress } from '../composables/useHosts'
import type { Host } from '../desktop'

const props = defineProps<{ initial: Host; busy: boolean; groups: string[] }>()
const emit = defineEmits<{ save: [host: Host]; cancel: [] }>()
const form = reactive({ ...props.initial })
const address = useTemplateRef('address')
const port = useTemplateRef('port')
const user = useTemplateRef('user')
const issue = shallowRef<'address' | 'port' | 'user'>()
const errorId = useId()

// A fresh draft can arrive while the previous dialog is still closing.
watch(
  () => props.initial,
  (host) => {
    Object.assign(form, host)
    issue.value = undefined
  },
)

function submit() {
  if (props.busy) return
  if (!validHostAddress(form.address)) {
    issue.value = 'address'
    address.value?.focus()
  } else if (!port.value?.validity.valid) {
    issue.value = 'port'
    port.value?.focus()
  } else if (!form.user || !user.value?.validity.valid) {
    issue.value = 'user'
    user.value?.focus()
  } else {
    issue.value = undefined
    emit('save', { ...form })
  }
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <fieldset class="form" :disabled="busy">
      <div class="endpoint">
        <label>
          主机地址
          <input
            ref="address"
            v-model.trim="form.address"
            data-autofocus
            placeholder="IP 地址或域名"
            required
            maxlength="253"
            spellcheck="false"
            :aria-invalid="issue === 'address'"
            :aria-describedby="issue === 'address' ? errorId : undefined"
            @input="issue === 'address' && (issue = undefined)"
          />
        </label>
        <label>
          端口
          <input
            ref="port"
            v-model.number="form.port"
            type="number"
            required
            min="1"
            max="65535"
            :aria-invalid="issue === 'port'"
            :aria-describedby="issue === 'port' ? errorId : undefined"
            @input="issue === 'port' && (issue = undefined)"
          />
        </label>
        <span v-if="issue === 'address'" :id="errorId" class="warning" role="alert">
          请输入有效的 IP 地址或域名
        </span>
        <span v-if="issue === 'port'" :id="errorId" class="warning port" role="alert">
          端口范围为 1–65535
        </span>
      </div>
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
            :aria-invalid="issue === 'user'"
            :aria-describedby="issue === 'user' ? errorId : undefined"
            @input="issue === 'user' && (issue = undefined)"
          />
        </label>
        <span v-if="issue === 'user'" :id="errorId" class="warning" role="alert">请输入有效的登录用户名</span>
      </div>
      <label>
        名称
        <input v-model.trim="form.name" placeholder="默认使用主机地址" maxlength="80" />
      </label>
      <label>
        分组
        <input v-model.trim="form.group" list="groups" placeholder="输入或选择分组" maxlength="40" />
      </label>
      <datalist id="groups"><option v-for="g in groups" :key="g" :value="g" /></datalist>
      <div class="actions">
        <button
          type="button"
          class="favorite"
          :aria-pressed="form.favorite"
          @click="form.favorite = !form.favorite"
        >
          <Star :fill="form.favorite ? 'currentColor' : 'none'" />
          收藏
        </button>
        <button type="button" class="button" @click="$emit('cancel')">取消</button>
        <button class="button primary" type="submit">{{ busy ? '保存中…' : '保存' }}</button>
      </div>
    </fieldset>
  </form>
</template>

<style scoped>
.form {
  display: grid;
  min-width: 0;
  gap: 16px;
}
.endpoint {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 92px;
  gap: 12px;
}
.endpoint,
.username {
  position: relative;
}
.warning {
  position: absolute;
  top: 100%;
  left: 0;
  font-size: 12px;
  line-height: 16px;
}
.port {
  left: auto;
  right: 0;
}
label {
  display: grid;
  gap: 6px;
  color: var(--label);
}
input {
  width: 100%;
  min-width: 0;
  height: var(--control-height);
  border: 1px solid var(--input-border);
  background: var(--input);
  padding: 0 10px;
  border-radius: var(--control-radius);
  color: var(--ink);
}
input:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
input[aria-invalid='true'] {
  border-color: var(--error);
}
input[aria-invalid='true']:focus {
  box-shadow: 0 0 0 1px var(--error);
}
.favorite {
  margin-right: auto;
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--muted);
  border-radius: 6px;
  padding: 6px;
  margin-left: -6px;
}
.favorite:enabled:hover {
  background: var(--hover);
}
.favorite[aria-pressed='true'] {
  color: var(--favorite);
}
.actions {
  margin-top: 8px;
}
</style>
