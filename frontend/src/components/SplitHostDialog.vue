<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { Columns2, Rows2, Search, Terminal, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import type { Axis } from '../terminal/layout'
import { localShells } from '../terminal/shells'
import { parseTarget } from '../composables/useHosts'
import type { HostPickerExtraSection, HostPickerItem } from '../hosts/picker'
import { message, rawMessage } from '../errors'
import { shellIcon } from './shellIcon'
import HostPickerList from './HostPickerList.vue'
import AppDialog from './ui/AppDialog.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{
  open: boolean
  hosts: Host[]
  initialAxis: Axis
  canSplitX: boolean
  canSplitY: boolean
}>()
const emit = defineEmits<{
  close: []
  select: [payload: { axis: Axis; host: Host | null; shell?: string }]
}>()

const input = useTemplateRef('input')
const pickerList = useTemplateRef('pickerList')
const query = shallowRef('')
const error = shallowRef('')
const axis = shallowRef<Axis>(props.initialAxis)

const axisOptions = computed(() => [
  { value: 'x', label: t('向右分屏'), icon: Columns2, disabled: !props.canSplitX },
  { value: 'y', label: t('向下分屏'), icon: Rows2, disabled: !props.canSplitY },
])

const extraSections = computed<HostPickerExtraSection[]>(() => {
  if (!localShells.value.length) return []
  return [
    {
      key: 'local',
      label: t('本地终端'),
      icon: Terminal,
      defaultExpanded: !props.hosts.length,
      items: localShells.value.map((sh) => ({
        id: sh.id,
        label: sh.name,
        detail: t('本地终端'),
        icon: shellIcon(sh.id, sh.name),
        searchText: sh.id,
      })),
    },
  ]
})

function setAxis(next: string) {
  if (next === 'x' && props.canSplitX) axis.value = 'x'
  else if (next === 'y' && props.canSplitY) axis.value = 'y'
}

function canUseActiveAxis() {
  return axis.value === 'x' ? props.canSplitX : props.canSplitY
}

watch([() => props.canSplitX, () => props.canSplitY], ([canX, canY]) => {
  if (!props.open) return
  if (axis.value === 'x' && !canX && canY) axis.value = 'y'
  else if (axis.value === 'y' && !canY && canX) axis.value = 'x'
})

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return
    query.value = ''
    error.value = ''
    axis.value =
      props.initialAxis === 'x'
        ? props.canSplitX
          ? 'x'
          : 'y'
        : props.canSplitY
          ? 'y'
          : 'x'
    pickerList.value?.reset()
    void nextTick(() => input.value?.focus({ preventScroll: true }))
  },
)

function pick(item: HostPickerItem) {
  if (!canUseActiveAxis()) {
    error.value = '当前区域空间不足，无法继续分屏'
    return
  }
  if (item.kind === 'host') {
    emit('select', { axis: axis.value, host: item.host })
  } else {
    emit('select', { axis: axis.value, host: null, shell: item.extra.id })
  }
}

function submit() {
  const picked = pickerList.value?.activeItem()
  if (picked) {
    pick(picked)
    return
  }
  const raw = query.value.trim()
  if (!raw) return
  if (!canUseActiveAxis()) {
    error.value = '当前区域空间不足，无法继续分屏'
    return
  }
  try {
    const parsed = parseTarget(raw)
    emit('select', { axis: axis.value, host: parsed })
  } catch (e) {
    const single = pickerList.value?.singleMatch()
    if (single) {
      pick(single)
      return
    }
    error.value = rawMessage(e)
    input.value?.focus()
  }
}

function clearQuery() {
  query.value = ''
  error.value = ''
  pickerList.value?.clearActive()
  input.value?.focus()
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Escape' && query.value) {
    event.preventDefault()
    event.stopPropagation()
    clearQuery()
    return
  }
  if (event.key === 'ArrowDown') {
    if (pickerList.value?.moveActive(1)) event.preventDefault()
  } else if (event.key === 'ArrowUp') {
    if (pickerList.value?.moveActive(-1)) event.preventDefault()
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('分屏连接主机')"
    :icon="axis === 'x' ? Columns2 : Rows2"
    :width="500"
    :error="error ? message(error) : undefined"
    @close="emit('close')"
  >
    <div class="split-body">
      <SegmentedControl :model-value="axis" :label="t('分屏方向')" :items="axisOptions" @update:model-value="setAxis" />

      <div class="picker-card">
        <form class="filter-bar" @submit.prevent="submit">
          <div class="search-box">
            <Search :size="14" class="search-icon" aria-hidden="true" />
            <input
              ref="input"
              v-model="query"
              data-autofocus
              type="text"
              class="search-input"
              :placeholder="t('搜索主机或输入 用户名@主机:端口')"
              :aria-label="t('搜索主机或输入 用户名@主机:端口')"
              autocomplete="off"
              spellcheck="false"
              @input=";(error = ''), pickerList?.clearActive()"
              @keydown="onKeydown"
            />
            <button
              v-if="query"
              type="button"
              class="search-clear"
              :aria-label="t('清除搜索')"
              @mousedown.prevent
              @click="clearQuery"
            >
              <X :size="13" aria-hidden="true" />
            </button>
          </div>
        </form>

        <HostPickerList
          ref="pickerList"
          class="choices"
          :hosts="hosts"
          :query="query"
          :extra-sections="extraSections"
          :label="t('选择远程主机')"
          :empty-text="query ? t('没有匹配的主机，按回车直接连接地址') : t('暂无可用主机')"
          show-favorite
          padding="6px 8px 8px"
          @select="pick"
        />
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.split-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.picker-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.filter-bar {
  flex: none;
  padding: 10px 12px;
  border-bottom: 1px solid var(--group-divider);
}
.search-box {
  position: relative;
  display: flex;
  align-items: center;
}
.search-icon {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}
.search-input {
  width: 100%;
  height: 32px;
  padding: 0 28px 0 30px;
  border: 1px solid var(--input-border);
  border-radius: 7px;
  background: var(--field-surface);
  color: var(--ink);
  font-size: 13px;
}
.search-input:focus-visible {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search-clear {
  position: absolute;
  right: 5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 5px;
  color: var(--muted);
}
.search-clear:hover {
  background: var(--hover);
  color: var(--ink);
}
.choices {
  max-height: min(420px, 56vh);
}
</style>
