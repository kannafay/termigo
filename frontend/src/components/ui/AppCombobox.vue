<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, shallowRef, useId, useTemplateRef, watch, type Component } from 'vue'
import { Check, ChevronDown, Layers, Plus } from 'lucide-vue-next'
import {
  ComboboxAnchor,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxItemIndicator,
  ComboboxPortal,
  ComboboxRoot,
  ComboboxTrigger,
} from 'reka-ui'
import ScrollArea from './ScrollArea.vue'
import { useOverlayZIndex } from './dialogLayer'

const props = defineProps<{
  label: string
  placeholder: string
  emptyLabel: string
  customLabel?: string
  items: readonly string[]
  maxlength: number
  icon: Component
  compact?: boolean
  autofocus?: boolean
  disabled?: boolean
  invalid?: boolean
  describedBy?: string
}>()
const emit = defineEmits<{ input: [] }>()
const value = defineModel<string>({ required: true })
const id = useId()
const open = shallowRef(false)
const filtering = shallowRef(false)
const inputRef = useTemplateRef<{ $el?: HTMLElement }>('inputRef')
const overlayZ = useOverlayZIndex(5)
const draft = computed(() => value.value.trim())
const query = computed(() => (filtering.value ? draft.value.toLowerCase() : ''))
const filteredItems = computed(() =>
  query.value ? props.items.filter((item) => item.toLowerCase().includes(query.value)) : props.items,
)
const showEmpty = computed(
  () => !query.value || props.emptyLabel.toLowerCase().includes(query.value),
)
const custom = computed(() => draft.value !== '' && !props.items.includes(draft.value))
// Keep free text separate from the selected option. Enter should accept an
// existing match before suggesting a new name.
const selected = computed(() => (custom.value ? '' : draft.value || null))

watch(open, (isOpen) => {
  if (!isOpen) filtering.value = false
})

function onInput() {
  filtering.value = true
  if (!open.value) open.value = true
  emit('input')
}

function onSelect(next: unknown) {
  filtering.value = false
  value.value = typeof next === 'string' ? next : ''
  emit('input')
}

function focus() {
  const el = inputRef.value?.$el
  if (el instanceof HTMLElement) el.focus()
}

defineExpose({ focus })
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
    <ComboboxRoot
      v-model:open="open"
      :model-value="selected"
      :disabled="disabled"
      ignore-filter
      open-on-click
      :reset-search-term-on-blur="false"
      :reset-search-term-on-select="false"
      @update:model-value="onSelect"
    >
      <ComboboxAnchor class="anchor" :class="{ compact }">
        <ComboboxInput
          :id="id"
          ref="inputRef"
          v-model="value"
          :data-autofocus="autofocus ? '' : undefined"
          :disabled="disabled"
          :placeholder="placeholder"
          :maxlength="maxlength"
          :aria-invalid="invalid || undefined"
          :aria-describedby="describedBy"
          spellcheck="false"
          @input="onInput"
        />
        <ComboboxTrigger
          class="arrow icon-btn"
          type="button"
          :disabled="disabled"
          :aria-label="t('选择{0}', label)"
        >
          <ChevronDown :size="compact ? 15 : 16" aria-hidden="true" />
        </ComboboxTrigger>
      </ComboboxAnchor>
      <ComboboxPortal>
        <!-- Keep the portalled list accessible on rapid reopen. The input
             announces the active item, so the list itself stays silent. -->
        <ComboboxContent
          position="popper"
          update-position-strategy="always"
          align="start"
          :side-offset="6"
          :collision-padding="10"
          hide-when-detached
          class="popup popup-surface combo-menu"
          :style="{ zIndex: overlayZ }"
          aria-live="off"
          :aria-label="label"
          :inert="!open"
        >
          <ScrollArea class="menu-scroll" padding="var(--menu-padding)">
            <ComboboxItem v-if="showEmpty" class="menu-item" :value="null" :text-value="emptyLabel">
              <Layers :size="15" aria-hidden="true" />
              <span class="name">{{ emptyLabel }}</span>
              <ComboboxItemIndicator><Check :size="15" aria-hidden="true" /></ComboboxItemIndicator>
            </ComboboxItem>
            <ComboboxItem
              v-for="item in filteredItems"
              :key="item"
              class="menu-item"
              :value="item"
              :text-value="item"
            >
              <component :is="icon" :size="15" aria-hidden="true" />
              <span class="name">{{ item }}</span>
              <ComboboxItemIndicator><Check :size="15" aria-hidden="true" /></ComboboxItemIndicator>
            </ComboboxItem>
            <ComboboxItem
              v-if="custom && draft !== emptyLabel"
              :key="draft"
              class="menu-item create"
              :value="draft"
              :text-value="value"
            >
              <Plus :size="15" aria-hidden="true" />
              <span class="name">{{ t('{0}「{1}」', customLabel ?? t('新建'), draft) }}</span>
            </ComboboxItem>
          </ScrollArea>
        </ComboboxContent>
      </ComboboxPortal>
    </ComboboxRoot>
  </div>
</template>

<style scoped>
.anchor {
  position: relative;
}
.anchor input {
  padding-inline-end: 36px;
}
.anchor.compact input {
  height: var(--control-height-sm);
  padding: 0 32px 0 11px;
  border-radius: var(--control-radius-sm);
  font-size: 13px;
}
.arrow {
  position: absolute;
  right: 4px;
  top: 4px;
}
.anchor.compact .arrow {
  width: 24px;
  height: 24px;
}
.arrow[aria-expanded='true'] svg {
  transform: rotate(180deg);
  color: var(--accent);
}
:deep(.combo-menu) {
  z-index: 12;
  width: var(--reka-combobox-trigger-width);
  max-height: min(204px, var(--reka-combobox-content-available-height));
  overflow: clip;
  transform-origin: var(--reka-combobox-content-transform-origin);
  --popup-scale: 0.97;
}
.menu-item {
  color: var(--label);
  padding-block: 6px;
}
.menu-item[aria-selected='true'],
.create {
  color: var(--accent);
}
.name {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
@media (prefers-reduced-motion: no-preference) {
  .arrow svg {
    transition:
      transform 150ms var(--ease),
      color 130ms var(--ease);
  }
}
</style>
