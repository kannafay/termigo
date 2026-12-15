<script setup lang="ts">
import { shallowRef, useTemplateRef } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import { Hosts, message } from '../desktop'
import AppDialog from './ui/AppDialog.vue'

const props = defineProps<{ create?: boolean }>()
const emit = defineEmits<{ unlocked: []; close: [] }>()
const password = useTemplateRef('password')
const repeat = useTemplateRef('repeat')
const busy = shallowRef(false)
const error = shallowRef('')

async function submit() {
  if (busy.value || !password.value) return
  if (props.create && repeat.value?.value !== password.value.value) {
    error.value = '两次输入的主密码不一致'
    repeat.value?.select()
    return
  }
  busy.value = true
  error.value = ''
  try {
    await Hosts.UnlockVault(password.value.value, !!props.create)
    emit('unlocked')
  } catch (e) {
    error.value = message(e)
    password.value?.select()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    open
    :title="create ? '设置主密码' : '解锁凭据库'"
    :icon="LockKeyhole"
    :description="create ? '换电脑时也需要这个主密码。忘记后无法恢复已保存的凭据。' : undefined"
    :busy="busy"
    @close="emit('close')"
  >
    <form class="form" :class="{ setup: create }" autocomplete="off" @submit.prevent.stop="submit">
      <label>
        主密码
        <input
          ref="password"
          type="password"
          autocomplete="new-password"
          data-autofocus
          required
          :placeholder="create ? '至少 8 个字符' : '输入主密码'"
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <label v-if="create">
        确认主密码
        <input
          ref="repeat"
          type="password"
          autocomplete="new-password"
          required
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <p v-if="error" role="alert" class="warning">{{ error }}</p>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="emit('close')">取消</button>
        <button class="button primary" type="submit" :disabled="busy">
          {{ busy ? '处理中…' : create ? '设置主密码' : '解锁' }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.form label + label,
.form .warning,
.setup {
  margin-top: 14px;
}
</style>
