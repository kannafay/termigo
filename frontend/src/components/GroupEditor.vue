<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Folder } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { validGroupName } from '../hosts/order'
import AppCombobox from './ui/AppCombobox.vue'

const props = defineProps<{ host: Host; renaming?: string; multiCount?: number; groups: string[]; busy: boolean }>()
const emit = defineEmits<{ save: [name: string]; cancel: [] }>()
const name = shallowRef(props.renaming || props.host.group)
const moving = computed(() => !!props.host.id || !!props.multiCount)
const renaming = computed(() => !!props.renaming)
const input = useTemplateRef('input')
const combobox = useTemplateRef('combobox')
const issue = shallowRef('')
const errorId = useId()

function selectGroup(group: string) {
  name.value = group
  issue.value = ''
}
watch(
  [() => props.host, () => props.renaming],
  ([host, target]) => selectGroup(target || host.group),
)

function submit() {
  if (props.busy) return
  const group = name.value.trim()
  if (!moving.value && !group) issue.value = t('请输入分组名称')
  else if (group && !validGroupName(group)) issue.value = t('分组名称包含不支持的字符')
  else if (!moving.value && (!renaming.value || group !== props.renaming) && props.groups.includes(group))
    issue.value = t('分组名称已存在')
  else if (group === t('未分组') && !props.groups.includes(group)) issue.value = t('请换一个分组名称')
  else {
    emit('save', group)
    return
  }
  if (moving.value) combobox.value?.focus()
  else input.value?.focus()
}
</script>

<template>
  <form class="form" @submit.prevent="submit">
    <AppCombobox
      v-if="moving"
      ref="combobox"
      v-model="name"
      :label="t('分组名称')"
      :placeholder="t('输入或选择分组')"
      :empty-label="t('未分组')"
      :icon="Folder"
      :items="groups"
      :maxlength="40"
      :disabled="busy"
      :invalid="!!issue"
      :described-by="issue ? errorId : undefined"
      autofocus
      @input="issue = ''"
    />
    <label v-else>
      {{ t('分组名称') }}
      <input
        ref="input"
        v-model="name"
        data-autofocus
        :disabled="busy"
        :placeholder="t('输入分组名称')"
        maxlength="40"
        :aria-invalid="!!issue"
        :aria-describedby="issue ? errorId : undefined"
        @input="issue = ''"
      />
    </label>
    <p v-if="issue" :id="errorId" class="warning" role="alert">{{ issue }}</p>
    <div class="actions">
      <button type="button" class="button" :disabled="busy" @click="emit('cancel')">{{ t('取消') }}</button>
      <button
        class="button primary"
        type="submit"
        :disabled="busy || (!multiCount && moving && name.trim() === host.group) || (renaming && name.trim() === props.renaming)"
      >
        {{ busy ? t('保存中…') : t('保存') }}
      </button>
    </div>
  </form>
</template>
