<script setup lang="ts">
import { computed, useId, type Component } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'
import {
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectItemText,
  SelectPortal,
  SelectRoot,
  SelectTrigger,
  SelectValue,
  SelectViewport,
} from 'reka-ui'
import AppTooltip from './AppTooltip.vue'
import ScrollArea from './ScrollArea.vue'
import { useOverlayZIndex } from './dialogLayer'

export type SelectOption = {
  value: string
  label: string
  detail?: string
  icon?: Component
  swatch?: string
}

const props = defineProps<{
  label: string
  items: readonly SelectOption[]
  icon?: Component
  hideLabel?: boolean
  compact?: boolean
  disabled?: boolean
}>()
const value = defineModel<string>({ required: true })
const id = useId()
const overlayZ = useOverlayZIndex(5)
const selectedOption = computed(() => props.items.find((item) => item.value === value.value))
const selectedIcon = computed(() => selectedOption.value?.icon ?? props.icon)
const selectedSwatch = computed(() => selectedOption.value?.swatch)
</script>

<template>
  <div class="field">
    <label v-if="!hideLabel" :for="id">{{ label }}</label>
    <SelectRoot v-model="value" :disabled="disabled">
      <SelectTrigger :id="id" class="select-trigger" :class="{ compact }" :aria-label="label">
        <span
          v-if="selectedSwatch"
          class="select-swatch"
          :style="{ backgroundColor: selectedSwatch }"
          aria-hidden="true"
        />
        <component :is="selectedIcon" v-else-if="selectedIcon" class="select-icon" :size="15" aria-hidden="true" />
        <SelectValue class="select-value" />
        <ChevronDown class="select-arrow" :size="16" aria-hidden="true" />
      </SelectTrigger>
      <SelectPortal>
        <SelectContent
          position="popper"
          :side-offset="6"
          :collision-padding="10"
          class="popup popup-surface select-menu"
          :style="{ zIndex: overlayZ }"
        >
          <ScrollArea class="menu-scroll" padding="var(--menu-padding)">
            <SelectViewport>
              <AppTooltip
                v-for="item in items"
                :key="item.value"
                :text="item.detail ? `${item.label}\n${item.detail}` : item.label"
                side="top"
                when-truncated
              >
                <SelectItem class="menu-item select-item" :value="item.value">
                  <span
                    v-if="item.swatch"
                    class="select-swatch"
                    :style="{ backgroundColor: item.swatch }"
                    aria-hidden="true"
                  />
                  <component :is="item.icon" v-else-if="item.icon" :size="15" aria-hidden="true" />
                  <span class="select-text">
                    <SelectItemText class="truncate">{{ item.label }}</SelectItemText>
                    <small v-if="item.detail" class="select-detail truncate">{{ item.detail }}</small>
                  </span>
                  <SelectItemIndicator class="select-check">
                    <Check :size="15" aria-hidden="true" />
                  </SelectItemIndicator>
                </SelectItem>
              </AppTooltip>
            </SelectViewport>
          </ScrollArea>
        </SelectContent>
      </SelectPortal>
    </SelectRoot>
  </div>
</template>

<style scoped>
.select-trigger {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
  height: var(--control-height);
  padding: 0 10px 0 12px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  color: var(--ink);
  box-shadow: 0 0 0 1px transparent;
  font: 14px/1.5 var(--font);
  text-align: left;
}
.select-trigger:enabled:hover {
  background: var(--field-hover);
  border-color: var(--input-border-hover);
}
.select-trigger.compact {
  height: var(--control-height-sm);
  padding: 0 9px 0 11px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  background: var(--field-surface);
  font-size: 13px;
}
.select-trigger:focus-visible,
.select-trigger[data-state='open'] {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.select-icon,
.select-arrow {
  color: var(--muted);
}
.select-swatch {
  flex: none;
  width: 11px;
  height: 11px;
  border-radius: 999px;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 18%, transparent);
}
.select-value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.select-trigger[data-state='open'] .select-arrow {
  transform: rotate(180deg);
  color: var(--accent);
}
:deep(.select-menu) {
  z-index: 12;
  min-width: var(--reka-select-trigger-width);
  max-width: min(360px, 90vw);
  max-height: min(240px, var(--reka-select-content-available-height));
  overflow: clip;
  transform-origin: var(--reka-select-content-transform-origin);
  --popup-scale: 0.97;
}
.select-item {
  color: var(--label);
  padding-block: 6px;
}
.select-item[data-state='checked'] {
  color: var(--accent);
}
.select-text {
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.select-detail {
  font-size: 11px;
  line-height: 1.35;
  color: var(--muted);
  font-family: var(--mono);
}
.select-check {
  display: inline-flex;
  margin-inline-start: 8px;
}
@media (prefers-reduced-motion: no-preference) {
  .select-trigger {
    transition:
      background-color 130ms var(--ease),
      border-color 110ms var(--focus-ease),
      box-shadow 110ms var(--focus-ease);
  }
  .select-arrow {
    transition:
      transform 150ms var(--ease),
      color 130ms var(--ease);
  }
}
</style>
