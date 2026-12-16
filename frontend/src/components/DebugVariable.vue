<script setup lang="ts">
import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { shallowRef, watch } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import type { Scope, Variable } from '../editor/debug'
import type { ProjectDebug } from '../composables/useProjectDebug'

const {
  item,
  load,
  depth = 0,
} = defineProps<{ item: Scope | Variable; load: ProjectDebug['variables']; depth?: number }>()
const value = 'value' in item ? item.value : undefined
const expanded = shallowRef(
  !('value' in item) && !item.expensive && item.presentationHint !== 'globals' && !/global/i.test(item.name),
)
const children = shallowRef<Variable[]>()
const error = shallowRef('')
const limit = shallowRef(100)
watch(
  expanded,
  async (open, _, onCleanup) => {
    if (!open || children.value) return
    let live = true
    onCleanup(() => {
      live = false
    })
    error.value = ''
    try {
      const result = await load(item.variablesReference)
      if (live) children.value = result
    } catch (e) {
      if (live) error.value = message(e)
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="variable">
    <component
      :is="item.variablesReference ? 'button' : 'div'"
      class="row"
      :class="{ group: !depth }"
      :aria-expanded="item.variablesReference ? expanded : undefined"
      @click="item.variablesReference && (expanded = !expanded)"
    >
      <span class="arrow"><ChevronRight v-if="item.variablesReference" :size="13" /></span>
      <bdi>{{ item.name }}</bdi>
      <span v-if="value !== undefined" class="value">{{ value }}</span>
      <span v-if="'type' in item && item.type" class="type">{{ item.type }}</span>
    </component>
    <div v-if="expanded" class="children">
      <p v-if="error" class="warning">{{ error }}</p>
      <p v-else-if="!children">{{ t('正在加载…') }}</p>
      <p v-else-if="!children.length">{{ t('无变量') }}</p>
      <template v-else>
        <DebugVariable
          v-for="(child, index) in children.slice(0, limit)"
          :key="index"
          :item="child"
          :load="load"
          :depth="depth + 1"
        />
        <button class="link" v-if="children.length > limit" @click="limit += 100">{{ t('显示更多') }}</button>
      </template>
    </div>
  </div>
</template>
<style scoped>
.variable {
  min-width: 0;
  font: 12px/18px var(--mono);
}
.row {
  width: 100%;
  min-height: 25px;
  display: flex;
  gap: 6px;
  align-items: baseline;
  text-align: left;
  border-radius: 5px;
  padding: 3px 5px;
  overflow-wrap: anywhere;
}
button.row:hover {
  background: var(--hover);
}
.row:not(button) {
  user-select: text;
}
.arrow {
  flex: none;
  width: 13px;
  align-self: center;
  color: var(--muted);
}
[aria-expanded='true'] .arrow {
  rotate: 90deg;
}
bdi {
  color: var(--code-type);
  min-width: 0;
}
.group bdi {
  font: 600 12px/18px var(--font);
  color: var(--label);
}
.value {
  color: var(--code-string);
  white-space: pre-wrap;
  min-width: 0;
}
.type {
  margin-left: auto;
  color: var(--muted);
  min-width: 0;
}
.children {
  margin-left: 11px;
  border-left: 1px solid var(--separator);
  padding-left: 3px;
}
.children p,
.children > .link {
  font: 12px/24px var(--font);
  margin-left: 20px;
}
</style>
