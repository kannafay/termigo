<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, onBeforeUnmount, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { ChevronDown, Highlighter, Minus, Plus, RotateCcw, Type } from 'lucide-vue-next'
import { activeTheme } from '../appearance'
import { settingsTarget } from '../settingsNav'
import { ansiKeys } from '../terminal/palette'
import {
  commitFontSize,
  inspectFontSize,
  maxSize,
  minSize,
  parseFont,
  terminalColors,
  terminalFont,
  useTerminalPreferences,
} from '../terminal/preferences'
import { highlightRules, highlightsEnabled } from '../terminal/highlights'
import { commandNotifyEnabled, setCommandNotify } from '../terminal/notify'
import { defaultLocalShell, localShellError, localShells, setDefaultLocalShell } from '../terminal/shells'
import { shellIcon } from './shellIcon'
import AppCombobox from './ui/AppCombobox.vue'
import AppSelect from './ui/AppSelect.vue'
import AppSwitch from './ui/AppSwitch.vue'
import ColorSwatch from './ui/ColorSwatch.vue'
import HighlightRules from './HighlightRules.vue'

const { family, size, setColor, resetColors, customized, error } = useTerminalPreferences()
const highlightOpen = shallowRef(false)
const ansiExpanded = shallowRef(false)
const defaultShellRow = useTemplateRef<HTMLElement>('defaultShellRow')
const flashingDefaultShell = shallowRef(false)
let flashStartTimer: ReturnType<typeof setTimeout> | undefined
let flashEndTimer: ReturnType<typeof setTimeout> | undefined

function triggerDefaultShellFlash() {
  clearTimeout(flashStartTimer)
  clearTimeout(flashEndTimer)
  flashingDefaultShell.value = false
  flashStartTimer = setTimeout(() => {
    defaultShellRow.value?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    flashingDefaultShell.value = true
    flashEndTimer = setTimeout(() => {
      flashingDefaultShell.value = false
    }, 1600)
  }, 140)
}

watch(
  settingsTarget,
  (target) => {
    if (target?.page !== 'terminal' || target.focus !== 'defaultShell') return
    void nextTick(triggerDefaultShellFlash)
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  clearTimeout(flashStartTimer)
  clearTimeout(flashEndTimer)
})
const ansiPreviewKeys = ansiKeys.slice(0, 8)
const enabledHighlightCount = computed(() => highlightRules.value.filter((rule) => rule.enabled).length)
const shellOptions = computed(() =>
  localShells.value.map((shell) => ({
    value: shell.id,
    label: shell.name,
    detail: shell.path || undefined,
    icon: shellIcon(shell.id, shell.name),
  })),
)
const selectedShell = computed({
  get: () => defaultLocalShell.value.id,
  set: (value: string) => {
    setDefaultLocalShell(value)
  },
})
const base = computed(() => [
  ['foreground', t('文字')], ['background', t('背景')], ['cursor', t('光标')], ['selectionBackground', t('选区')],
] as const)
const ansiRows = computed(() => {
  const labels = [t('黑'), t('红'), t('绿'), t('黄'), t('蓝'), t('紫'), t('青'), t('白')]
  const mapRow = (offset: number) =>
    ansiKeys.slice(offset, offset + 8).map((name, i) => ({
      name,
      label: t('{0}{1}色', offset >= 8 ? t('亮') : '', labels[i]),
    }))
  return [
    { key: 'normal', label: t('标准'), items: mapRow(0) },
    { key: 'bright', label: t('高亮'), items: mapRow(8) },
  ] as const
})
const font = shallowRef(family.value)
const candidates = [
  'Consolas', 'Cascadia Mono', 'Cascadia Code', 'JetBrains Mono', 'Fira Code', 'Source Code Pro',
  'Lucida Console', 'Courier New',
]
// If both generic fallbacks yield the same width, the named font resolved.
const context = document.createElement('canvas').getContext('2d')
function available(name: string) {
  if (!context) return true
  function width(fallback: string) {
    context!.font = '18px "' + name + '", ' + fallback
    return context!.measureText('Termigo iW 0123').width
  }
  return width('monospace') === width('serif')
}
const fonts = candidates.filter(available)
const missing = computed(() => font.value.trim() && (!parseFont(font.value) || !available(parseFont(font.value))))
const sizeId = useId()
const sizeErrorId = useId()
const sizeText = shallowRef(String(size.value))
const sizeError = shallowRef('')
const editingSize = shallowRef(false)
watch(font, (value) => (family.value = value))
watch(family, (value) => {
  if (value !== parseFont(font.value)) font.value = value
})
watch(size, (value) => {
  if (!editingSize.value) {
    sizeText.value = String(value)
    sizeError.value = ''
  }
})
function onSizeInput(event: Event) {
  const raw = (event.target as HTMLInputElement).value
  sizeText.value = raw
  const check = inspectFontSize(raw)
  if (check.state === 'valid') {
    size.value = check.value
    sizeError.value = ''
  } else if (check.state === 'empty') {
    sizeError.value = ''
  } else if (check.state === 'range') {
    sizeError.value = check.partial ? '' : t('字号范围为 {0}–{1}', minSize, maxSize)
  } else {
    sizeError.value = t('请输入 {0}–{1} 的整数', minSize, maxSize)
  }
}
function commitSize() {
  const next = commitFontSize(sizeText.value, size.value)
  size.value = next
  sizeText.value = String(next)
  sizeError.value = ''
}
function stepSize(delta: number) {
  const next = Math.min(maxSize, Math.max(minSize, size.value + delta))
  size.value = next
  sizeText.value = String(next)
  sizeError.value = ''
}
function onSizeKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter') {
    event.preventDefault()
    commitSize()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    sizeText.value = String(size.value)
    sizeError.value = ''
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    stepSize(1)
  } else if (event.key === 'ArrowDown') {
    event.preventDefault()
    stepSize(-1)
  }
}
const preview = computed(() => ({
  ...terminalFont.value,
  fontSize: terminalFont.value.fontSize + 'px',
  backgroundColor: terminalColors.value.background,
  color: terminalColors.value.foreground,
}))
</script>

<template>
  <div class="terminal-settings">
    <section class="pref-section">
      <h3>{{ t('字体与预览') }}</h3>
      <div class="pref-card section-stack">
        <div class="preview" :style="preview" :aria-label="t('终端预览')">
          <div><span :style="{ color: terminalColors.green }">termigo</span> <span :style="{ color: terminalColors.blue }">~/project</span> $ git status</div>
          <div><span :style="{ color: terminalColors.yellow }"> M </span><span :style="{ backgroundColor: terminalColors.selectionBackground }">src/main.ts</span></div>
          <div>$ <span class="cursor" :style="{ backgroundColor: terminalColors.cursor }"></span></div>
        </div>
        <div class="typography form">
          <AppCombobox
            v-model="font"
            :label="t('终端字体')"
            :placeholder="t('默认等宽字体')"
            :empty-label="t('默认等宽字体')"
            :custom-label="t('使用')"
            :items="fonts"
            :maxlength="80"
            :icon="Type"
            compact
          />
          <div class="field">
            <label :for="sizeId">{{ t('终端字号') }}</label>
            <div class="stepper" :data-invalid="!!sizeError || undefined">
              <button
                type="button"
                class="icon-btn"
                :aria-label="t('减小字号')"
                :disabled="size <= minSize"
                @mousedown.prevent
                @click="stepSize(-1)"
              >
                <Minus />
              </button>
              <input
                :id="sizeId"
                class="size-input"
                type="text"
                inputmode="numeric"
                role="spinbutton"
                autocomplete="off"
                spellcheck="false"
                maxlength="3"
                :value="sizeText"
                :aria-valuenow="size"
                :aria-valuemin="minSize"
                :aria-valuemax="maxSize"
                :aria-invalid="!!sizeError"
                :aria-describedby="sizeError ? sizeErrorId : undefined"
                @focus="editingSize = true"
                @blur=";(editingSize = false), commitSize()"
                @input="onSizeInput"
                @keydown="onSizeKeydown"
              />
              <button
                type="button"
                class="icon-btn"
                :aria-label="t('增大字号')"
                :disabled="size >= maxSize"
                @mousedown.prevent
                @click="stepSize(1)"
              >
                <Plus />
              </button>
            </div>
          </div>
        </div>
        <p v-if="sizeError" :id="sizeErrorId" class="warning" role="alert">{{ sizeError }}</p>
        <p v-if="missing" class="warning" role="status">{{ t('字体不可用，已回退到默认等宽字体') }}</p>
      </div>
    </section>

    <section class="pref-section">
      <h3>{{ t('终端选项') }}</h3>
      <div class="pref-card section-rows">
        <div
          v-if="shellOptions.length > 1"
          ref="defaultShellRow"
          class="pref-row"
          :class="{ 'pref-flash': flashingDefaultShell }"
        >
          <span class="row-label">{{ t('默认本地终端') }}</span>
          <AppSelect
            v-model="selectedShell"
            class="shell-select"
            :label="t('默认本地终端')"
            :items="shellOptions"
            hide-label
            compact
          />
        </div>
        <div class="pref-row">
          <span class="row-label">{{ t('耗时命令完成通知') }}</span>
          <AppSwitch
            :model-value="commandNotifyEnabled"
            :aria-label="t('耗时命令完成通知')"
            @update:model-value="setCommandNotify"
          />
        </div>
        <div class="pref-row">
          <span class="row-label">
            {{ t('关键词高亮') }}
            <small class="row-meta">
              {{ highlightsEnabled ? t('已启用 · {0} 条', enabledHighlightCount) : t('已关闭') }}
            </small>
          </span>
          <button type="button" class="button compact-btn" @click="highlightOpen = true">
            <Highlighter :size="14" aria-hidden="true" />
            {{ t('管理规则') }}
          </button>
        </div>
      </div>
    </section>

    <section class="pref-section">
      <div class="section-head">
        <h3>{{ activeTheme === 'dark' ? t('深色方案') : t('浅色方案') }}</h3>
        <button type="button" class="text-action reset-colors" :disabled="!customized" @click="resetColors">
          <RotateCcw :size="13" aria-hidden="true" />{{ t('恢复默认配色') }}
        </button>
      </div>
      <div class="pref-card colors-card">
        <div class="base-grid">
          <ColorSwatch
            v-for="[key, label] in base"
            :key="key"
            variant="row"
            :color="terminalColors[key].slice(0, 7)"
            :label="label"
            @change="setColor(key, $event)"
          />
        </div>
        <div class="ansi-section">
          <button
            type="button"
            class="ansi-toggle"
            :aria-expanded="ansiExpanded"
            @click="ansiExpanded = !ansiExpanded"
          >
            <span class="row-label">{{ t('ANSI 16 色') }}</span>
            <span class="ansi-toggle-right">
              <span class="ansi-preview" :class="{ hidden: ansiExpanded }" aria-hidden="true">
                <span
                  v-for="name in ansiPreviewKeys"
                  :key="name"
                  class="ansi-mini-dot"
                  :style="{ backgroundColor: terminalColors[name] }"
                />
              </span>
              <ChevronDown class="ansi-chevron" :size="15" aria-hidden="true" />
            </span>
          </button>
          <div v-if="ansiExpanded" class="ansi-panel" role="group" :aria-label="t('ANSI 颜色')">
            <template v-for="row in ansiRows" :key="row.key">
              <span class="ansi-label">{{ row.label }}</span>
              <div class="ansi-dots">
                <ColorSwatch
                  v-for="{ name, label } in row.items"
                  :key="name"
                  variant="dot"
                  :color="terminalColors[name]"
                  :label="'ANSI ' + label"
                  @change="setColor(name, $event)"
                />
              </div>
            </template>
          </div>
        </div>
      </div>
    </section>

    <p v-if="error || localShellError" class="warning" role="alert">{{ error || localShellError }}</p>
  </div>
  <HighlightRules :open="highlightOpen" @close="highlightOpen = false" />
</template>

<style scoped>
.terminal-settings {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
}
.pref-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
}
.pref-section > h3 {
  padding-inline: 14px;
}
.pref-section h3 {
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-inline: 14px 4px;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.section-stack {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  padding: 14px;
}
.section-rows {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.pref-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 48px;
  padding: 8px 14px;
}
.pref-row + .pref-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.row-label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  color: var(--ink);
}
.row-meta {
  font-size: 12px;
  color: var(--muted);
}
.shell-select {
  width: auto;
  min-width: 180px;
  max-width: 100%;
  flex: none;
}
.preview {
  display: grid;
  align-content: center;
  height: 104px;
  padding: 0 16px;
  border-radius: 9px;
  border: 1px solid var(--separator);
  line-height: 1.25;
  overflow: hidden;
}
.preview div {
  white-space: pre;
}
.cursor {
  display: inline-block;
  width: 2px;
  height: 1em;
  vertical-align: -0.15em;
}
.typography {
  grid-template-columns: minmax(0, 1fr) 112px;
  gap: 12px;
}
.stepper {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-inline: 3px;
  height: var(--control-height-sm);
  font-size: 13px;
  background: var(--field-surface);
  color: var(--ink);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  font-variant-numeric: tabular-nums;
}
.stepper .icon-btn {
  width: 24px;
  height: 24px;
}
.stepper:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.stepper[data-invalid='true'] {
  border-color: var(--error);
}
.stepper[data-invalid='true']:focus-within {
  box-shadow: 0 0 0 1px var(--error);
}
.stepper .size-input {
  width: 100%;
  min-width: 0;
  height: 100%;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  padding: 0;
  text-align: center;
  color: var(--ink);
  font: 13px/1 var(--font);
  font-variant-numeric: tabular-nums;
}
.stepper .size-input:focus {
  outline: none;
  border-color: transparent;
  box-shadow: none;
}
@media (prefers-reduced-motion: no-preference) {
  .stepper {
    transition:
      border-color 90ms var(--focus-ease),
      box-shadow 120ms var(--focus-ease);
  }
}
.reset-colors {
  height: 24px;
  margin-block: -4px;
  padding-inline: 6px;
  font-size: 12px;
  font-weight: 400;
  color: var(--muted);
  gap: 5px;
  border-radius: 6px;
}
.reset-colors:enabled:hover {
  color: var(--accent);
  background: var(--hover);
}
.colors-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.base-grid {
  position: relative;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.base-grid::before,
.base-grid::after {
  content: '';
  position: absolute;
  pointer-events: none;
}
.base-grid::before {
  top: 50%;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
}
.base-grid::after {
  left: 50%;
  top: 10px;
  bottom: 10px;
  width: 0;
  border-left: 1px solid var(--group-divider);
}
.ansi-section {
  position: relative;
}
.ansi-section::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.ansi-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  min-height: 46px;
  padding: 8px 14px;
  color: var(--ink);
}
.ansi-toggle:hover {
  background: var(--hover);
}
.ansi-toggle-right {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
.ansi-preview {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.ansi-preview.hidden {
  opacity: 0;
}
.ansi-mini-dot {
  width: 9px;
  height: 9px;
  border-radius: 999px;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.ansi-chevron {
  color: var(--muted);
}
.ansi-toggle[aria-expanded='true'] .ansi-chevron {
  transform: rotate(180deg);
}
.ansi-panel {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: center;
  gap: 10px 16px;
  padding: 4px 14px 14px;
}
.ansi-label {
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
}
.ansi-dots {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
}
@media (prefers-reduced-motion: no-preference) {
  .ansi-preview {
    transition: opacity 140ms var(--ease);
  }
  .ansi-chevron {
    transition: transform 160ms var(--ease);
  }
}
@media (max-width: 480px) {
  .base-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .base-grid::before,
  .base-grid::after {
    display: none;
  }
  .ansi-dots {
    justify-content: space-between;
    gap: 4px;
  }
}
.pref-row.pref-flash {
  background: color-mix(in srgb, var(--accent) 16%, transparent);
  box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 55%, transparent);
}
.pref-row.pref-flash:first-child {
  border-top-left-radius: 10px;
  border-top-right-radius: 10px;
}
.pref-row.pref-flash:last-child {
  border-bottom-left-radius: 10px;
  border-bottom-right-radius: 10px;
}
@media (prefers-reduced-motion: no-preference) {
  .pref-row.pref-flash {
    animation: pref-row-flash 1.5s var(--ease) both;
  }
  @keyframes pref-row-flash {
    0% {
      background: transparent;
      box-shadow: inset 0 0 0 1.5px transparent;
    }
    18% {
      background: color-mix(in srgb, var(--accent) 20%, transparent);
      box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 68%, transparent);
    }
    42% {
      background: color-mix(in srgb, var(--accent) 5%, transparent);
      box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 20%, transparent);
    }
    66% {
      background: color-mix(in srgb, var(--accent) 18%, transparent);
      box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 60%, transparent);
    }
    100% {
      background: transparent;
      box-shadow: inset 0 0 0 1.5px transparent;
    }
  }
}
</style>
