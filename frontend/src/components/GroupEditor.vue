<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Check, Folder, Layers } from 'lucide-vue-next'
import type { Host } from '../desktop'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ host: Host; renaming?: string; groups: string[]; busy: boolean }>()
const emit = defineEmits<{ save: [name: string]; cancel: [] }>()
const name = shallowRef(props.renaming || props.host.group)
const moving = computed(() => !!props.host.id)
const renaming = computed(() => !!props.renaming)
const input = useTemplateRef('input')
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
  else if (!moving.value && (!renaming.value || group !== props.renaming) && props.groups.includes(group))
    issue.value = t('分组名称已存在')
  else if (group === t('未分组') && !props.groups.includes(group)) issue.value = t('请换一个分组名称')
  else {
    emit('save', group)
    return
  }
  input.value?.focus()
}
</script>

<template>
  <form class="form" @submit.prevent="submit">
    <label>
      {{ t('分组名称') }}
      <input
        ref="input"
        v-model="name"
        data-autofocus
        :disabled="busy"
        :placeholder="moving ? t('未分组') : t('输入分组名称')"
        maxlength="40"
        :aria-invalid="!!issue"
        :aria-describedby="issue ? errorId : undefined"
        @input="issue = ''"
      />
    </label>
    <p v-if="issue" :id="errorId" class="warning" role="alert">{{ issue }}</p>
    <ScrollArea v-if="moving" class="group-scroll">
      <div class="choices" role="group" :aria-label="t('选择分组')">
        <button
          v-for="group in [...groups, '']"
          :key="group"
          type="button"
          :disabled="busy"
          :aria-pressed="name.trim() === group"
          @click="selectGroup(group)"
        >
          <Folder v-if="group" />
          <Layers v-else />
          <span class="truncate">{{ group || t('未分组') }}</span>
          <Check v-if="name.trim() === group" class="ml-auto" />
        </button>
      </div>
    </ScrollArea>
    <div class="actions">
      <button type="button" class="button" :disabled="busy" @click="emit('cancel')">{{ t('取消') }}</button>
      <button
        class="button primary"
        type="submit"
        :disabled="busy || (moving && name.trim() === host.group) || (renaming && name.trim() === props.renaming)"
      >
        {{ busy ? t('保存中…') : t('保存') }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.group-scroll {
  max-height: min(220px, 34vh);
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.choices {
  display: grid;
  align-content: start;
  grid-template-columns: minmax(0, 1fr);
  padding: 4px;
  gap: 2px;
}
.choices button {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-inline: 10px;
  height: var(--control-height);
  border-radius: 7px;
  color: var(--label);
}
.choices button:enabled:hover {
  background: var(--hover);
}
.choices button[aria-pressed='true'] {
  background: var(--accent-soft);
  color: var(--accent);
}
</style>
