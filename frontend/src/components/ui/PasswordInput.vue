<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Eye, EyeOff } from 'lucide-vue-next'

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  modelValue?: string
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const input = useTemplateRef('input')
const revealed = shallowRef(false)
const controlledValue = computed(() => (props.modelValue !== undefined ? { value: props.modelValue } : {}))

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) revealed.value = false
  },
)
watch(
  () => props.modelValue,
  (value) => {
    if (value === '') revealed.value = false
  },
)

function onInput(event: Event) {
  if (props.modelValue !== undefined) {
    emit('update:modelValue', (event.target as HTMLInputElement).value)
  }
}

function toggle() {
  if (props.disabled) return
  revealed.value = !revealed.value
}

defineExpose({
  focus: (options?: FocusOptions) => input.value?.focus(options),
  select: () => input.value?.select(),
  get value() {
    return input.value?.value ?? ''
  },
  set value(next: string) {
    if (input.value) input.value.value = next
    if (!next) revealed.value = false
  },
})
</script>

<template>
  <div class="password-field">
    <input
      ref="input"
      v-bind="{ ...$attrs, ...controlledValue }"
      class="password-input"
      :type="revealed ? 'text' : 'password'"
      :disabled="disabled"
      @input="onInput"
    />
    <button
      v-if="!disabled"
      type="button"
      class="icon-btn toggle"
      :aria-label="revealed ? t('隐藏密码') : t('显示密码')"
      :aria-pressed="revealed"
      @mousedown.prevent
      @click.stop="toggle"
    >
      <EyeOff v-if="revealed" :size="15" aria-hidden="true" />
      <Eye v-else :size="15" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.password-field {
  position: relative;
  width: 100%;
  min-width: 0;
}
.password-input {
  padding-inline-end: 36px;
}
.toggle {
  position: absolute;
  top: 50%;
  right: 4px;
  translate: 0 -50%;
}
</style>
