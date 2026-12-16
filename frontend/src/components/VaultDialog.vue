<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, useId, useTemplateRef } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import { Hosts, message } from '../desktop'
import AppDialog from './ui/AppDialog.vue'

const props = defineProps<{ create?: boolean }>()
const emit = defineEmits<{ unlocked: []; close: [] }>()
const password = useTemplateRef('password')
const repeat = useTemplateRef('repeat')
const busy = shallowRef(false)
const error = shallowRef('')
const errorId = useId()
const mismatch = shallowRef(false)

async function submit() {
  if (busy.value || !password.value) return
  mismatch.value = false
  if (!password.value.value) {
    error.value = t('请输入主密码')
    password.value.focus()
    return
  }
  if (props.create && repeat.value?.value !== password.value.value) {
    mismatch.value = true
    error.value = repeat.value?.value ? t('两次输入的主密码不一致') : t('请再次输入主密码')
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
    :title="create ? t('设置主密码') : t('解锁凭据库')"
    :icon="LockKeyhole"
    :description="create ? t('换电脑时也需要这个主密码。忘记后无法恢复已保存的凭据。') : undefined"
    :busy="busy"
    @close="emit('close')"
  >
    <form novalidate class="form" autocomplete="off" @submit.prevent.stop="submit">
      <label>
        {{ t('主密码') }}
        <input
          ref="password"
          type="password"
          autocomplete="new-password"
          data-autofocus
          required
          :placeholder="create ? t('至少 8 个字符') : t('输入主密码')"
          :aria-invalid="!!error && !mismatch"
          :aria-describedby="error && !mismatch ? errorId : undefined"
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <label v-if="create">
        {{ t('确认主密码') }}
        <input
          ref="repeat"
          type="password"
          autocomplete="new-password"
          :placeholder="t('再次输入主密码')"
          :aria-invalid="!!error && mismatch"
          :aria-describedby="error && mismatch ? errorId : undefined"
          required
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <p v-if="error" :id="errorId" role="alert" class="warning">{{ error }}</p>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="emit('close')">{{ t('取消') }}</button>
        <button class="button primary" type="submit" :disabled="busy">
          {{ busy ? t('处理中…') : create ? t('设置主密码') : t('解锁') }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>
