<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import { Hosts, message } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import PasswordInput from './ui/PasswordInput.vue'

const props = withDefaults(defineProps<{ open?: boolean; create?: boolean }>(), { open: true })
const emit = defineEmits<{ unlocked: []; close: [] }>()
const password = useTemplateRef('password')
const repeat = useTemplateRef('repeat')
const busy = shallowRef(false)
const error = shallowRef('')
const errorId = useId()
const mismatch = shallowRef(false)
// Keep the mode stable during the exit animation so title and fields do not flicker while closing.
const creating = computed<boolean>((prev) => (props.open ? !!props.create : prev ?? !!props.create))

watch(
  () => props.open,
  (open) => {
    if (!open) return
    error.value = ''
    mismatch.value = false
    if (password.value) password.value.value = ''
    if (repeat.value) repeat.value.value = ''
  },
)

async function submit() {
  if (busy.value || !password.value) return
  mismatch.value = false
  if (!password.value.value) {
    error.value = t('请输入主密码')
    password.value.focus()
    return
  }
  if (creating.value && repeat.value?.value !== password.value.value) {
    mismatch.value = true
    error.value = repeat.value?.value ? t('两次输入的主密码不一致') : t('请再次输入主密码')
    repeat.value?.select()
    return
  }
  busy.value = true
  error.value = ''
  try {
    await Hosts.UnlockVault(password.value.value, creating.value)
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
    :open="open"
    :width="440"
    :title="creating ? t('设置主密码') : t('解锁凭据库')"
    :icon="LockKeyhole"
    :description="
      creating
        ? t('换电脑时也需要这个主密码。忘记后无法恢复已保存的凭据。')
        : t('输入原主密码以完成迁移，此后将由 Windows 自动保护，不再弹窗解锁。')
    "
    :busy="busy"
    @close="emit('close')"
  >
    <form novalidate class="form" autocomplete="off" @submit.prevent.stop="submit">
      <label>
        {{ t('主密码') }}
        <PasswordInput
          ref="password"
          autocomplete="new-password"
          data-autofocus
          required
          :placeholder="creating ? t('至少 8 个字符') : t('输入主密码')"
          :aria-invalid="!!error && !mismatch"
          :aria-describedby="error && !mismatch ? errorId : undefined"
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <label v-if="creating">
        {{ t('确认主密码') }}
        <PasswordInput
          ref="repeat"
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
          {{ busy ? t('处理中…') : creating ? t('设置主密码') : t('解锁') }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>
