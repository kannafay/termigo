<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, shallowRef, useId, type Component } from 'vue'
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
import AppTooltip from './AppTooltip.vue'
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
}>()
const value = defineModel<string>({ required: true })
const id = useId()
const open = shallowRef(false)
const overlayZ = useOverlayZIndex(5)
const draft = computed(() => value.value.trim())
const custom = computed(() => draft.value !== '' && !props.items.includes(draft.value))
// Keep free text separate from the selected option. Enter should accept an
// existing match before suggesting a new name.
const selected = computed(() => (custom.value ? '' : draft.value || null))
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
    <ComboboxRoot
      v-model:open="open"
      :model-value="selected"
      open-on-click
      :reset-search-term-on-blur="false"
      :reset-search-term-on-select="false"
      @update:model-value="value = $event ?? ''"
    >
      <ComboboxAnchor class="anchor">
        <ComboboxInput
          :id="id"
          v-model="value"
          :placeholder="placeholder"
          :maxlength="maxlength"
          spellcheck="false"
        />
        <AppTooltip :text="t('选择{0}', label)" :disabled="open">
          <ComboboxTrigger class="arrow icon-btn" type="button" :aria-label="t('选择{0}', label)">
            <ChevronDown aria-hidden="true" />
          </ComboboxTrigger>
        </AppTooltip>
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
            <ComboboxItem class="menu-item" :value="null" :text-value="emptyLabel">
              <Layers :size="15" aria-hidden="true" />
              <span class="name">{{ emptyLabel }}</span>
              <ComboboxItemIndicator><Check :size="15" aria-hidden="true" /></ComboboxItemIndicator>
            </ComboboxItem>
            <ComboboxItem
              v-for="item in items"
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
              <span class="name">{{ customLabel ?? t('新建') }}「{{ draft }}」</span>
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
.arrow {
  position: absolute;
  right: 4px;
  top: 4px;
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
