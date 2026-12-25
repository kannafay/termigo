<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, shallowRef } from 'vue'
import { RotateCcw } from 'lucide-vue-next'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { hostColorTokens, isBrandHostIcon, normalizeHostColor, normalizeHostIcon } from '../../hosts/appearance'
import { hostBrandIconPresets, hostColorPresets, hostIconComponent, hostIconPresets } from '../hostAppearance'
import AppTooltip from './AppTooltip.vue'
import { useOverlayZIndex } from './dialogLayer'

const icon = defineModel<string | undefined>('icon')
const color = defineModel<string | undefined>('color')

const open = shallowRef(false)
const overlayZ = useOverlayZIndex(5)

const activeIconId = computed(() => normalizeHostIcon(icon.value))
const activeColorId = computed(() => normalizeHostColor(color.value))
const activeIsBrand = computed(() => isBrandHostIcon(activeIconId.value))
const activeIcon = computed(() => hostIconComponent(activeIconId.value))
const activeTokens = computed(() => hostColorTokens(activeColorId.value, activeIconId.value))
const generalSelectedTokens = computed(() => hostColorTokens(activeColorId.value))
const badgeVars = computed(() => ({
  '--badge-fg': activeTokens.value.fg,
  '--badge-bg': activeTokens.value.bg,
  '--badge-bg-hover':
    activeIsBrand.value && !activeColorId.value
      ? 'var(--host-brand-bg-hover)'
      : 'color-mix(in srgb, var(--badge-fg) 20%, transparent)',
}))
const brandSelectedStyle = computed(() => {
  const ring = activeColorId.value ? activeTokens.value.fg : 'var(--accent)'
  return {
    color: activeTokens.value.fg,
    backgroundColor: activeTokens.value.bg,
    boxShadow: `inset 0 0 0 1px color-mix(in srgb, ${ring} 55%, transparent)`,
  }
})
const customized = computed(() => activeIconId.value !== '' || activeColorId.value !== '')

function reset() {
  icon.value = ''
  color.value = ''
}
</script>

<template>
  <PopoverRoot v-model:open="open" modal>
    <PopoverTrigger as-child>
      <button
        type="button"
        class="badge-trigger"
        :class="{ open }"
        :style="badgeVars"
        :aria-label="t('主机图标与颜色')"
      >
        <component :is="activeIcon" :size="16" aria-hidden="true" />
      </button>
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        class="icon-popover popup popup-surface"
        :style="{ zIndex: overlayZ }"
        side="bottom"
        align="start"
        :side-offset="8"
        :collision-padding="12"
      >
        <div class="section-head">
          <span class="section-label">{{ t('通用图标') }}</span>
          <button type="button" class="text-action reset-btn" :disabled="!customized" @click="reset">
            <RotateCcw :size="12" aria-hidden="true" />{{ t('恢复默认') }}
          </button>
        </div>
        <div class="icon-grid" role="radiogroup" :aria-label="t('通用图标')">
          <AppTooltip v-for="preset in hostIconPresets" :key="preset.id || 'default'" :text="preset.label" side="top">
            <button
              type="button"
              role="radio"
              class="icon-option"
              :aria-label="preset.label"
              :aria-checked="activeIconId === preset.id"
              :style="activeIconId === preset.id ? { color: generalSelectedTokens.fg, backgroundColor: generalSelectedTokens.bg } : undefined"
              @click="icon = preset.id"
            >
              <component :is="preset.icon" :size="16" aria-hidden="true" />
            </button>
          </AppTooltip>
        </div>
        <span class="section-label brand-label">{{ t('系统与环境') }}</span>
        <div class="icon-grid" role="radiogroup" :aria-label="t('系统与环境')">
          <AppTooltip v-for="preset in hostBrandIconPresets" :key="preset.id" :text="preset.label" side="top">
            <button
              type="button"
              role="radio"
              class="icon-option brand-option"
              :aria-label="preset.label"
              :aria-checked="activeIconId === preset.id"
              :style="activeIconId === preset.id ? brandSelectedStyle : undefined"
              @click="icon = preset.id"
            >
              <component :is="preset.icon" :size="17" aria-hidden="true" />
            </button>
          </AppTooltip>
        </div>
        <div class="divider" aria-hidden="true" />
        <span class="section-label">{{ t('颜色') }}</span>
        <div class="color-row" role="radiogroup" :aria-label="t('颜色')">
          <AppTooltip v-for="preset in hostColorPresets" :key="preset.id || 'default'" :text="preset.label" side="bottom">
            <button
              type="button"
              role="radio"
              class="color-dot"
              :aria-label="preset.label"
              :aria-checked="activeColorId === preset.id"
              :style="{ backgroundColor: preset.color }"
              @click="color = preset.id"
            />
          </AppTooltip>
        </div>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>

<style scoped>
.badge-trigger {
  flex: none;
  display: inline-grid;
  place-items: center;
  width: var(--control-height);
  height: var(--control-height);
  border-radius: var(--control-radius);
  color: var(--badge-fg);
  background: var(--badge-bg);
}
.badge-trigger:hover {
  background: var(--badge-bg-hover);
}
.badge-trigger.open,
.badge-trigger:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}
:deep(.icon-popover) {
  width: 238px;
  padding: 12px;
  display: grid;
  gap: 8px;
  outline: none;
  transform-origin: var(--reka-popover-content-transform-origin);
  --popup-scale: 0.96;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.section-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  line-height: 1.3;
}
.brand-label {
  margin-top: 2px;
}
.reset-btn {
  height: 22px;
  padding-inline: 5px;
  gap: 4px;
  font-size: 11.5px;
  border-radius: 5px;
  color: var(--muted);
}
.reset-btn:enabled:hover {
  color: var(--accent);
  background: var(--hover);
}
.icon-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 4px;
}
.icon-option {
  display: grid;
  place-items: center;
  height: 32px;
  border-radius: 7px;
  color: var(--muted);
}
.brand-option {
  color: var(--ink);
}
.icon-option:hover:not([aria-checked='true']) {
  background: var(--hover);
  color: var(--ink);
}
.divider {
  height: 0;
  margin-block: 2px;
  border-top: 1px solid var(--group-divider);
}
.color-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-block: 2px;
}
.color-dot {
  width: 20px;
  height: 20px;
  border-radius: 999px;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.color-dot:hover,
.color-dot[aria-checked='true'],
.color-dot:focus-visible {
  outline: none;
  box-shadow:
    inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent),
    0 0 0 2px var(--panel),
    0 0 0 3.5px var(--accent);
}
@media (prefers-reduced-motion: no-preference) {
  .badge-trigger {
    transition:
      background-color 130ms var(--ease),
      color 130ms var(--ease);
  }
  .color-dot {
    transition: box-shadow 120ms var(--ease);
  }
}
</style>
