<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, watch } from 'vue'
import { Highlighter, Minus, Plus, RotateCcw, Type } from 'lucide-vue-next'
import { activeTheme } from '../appearance'
import { ansiKeys } from '../terminal/palette'
import { maxSize, minSize, parseFont, terminalColors, terminalFont, useTerminalPreferences } from '../terminal/preferences'
import { highlightRules, highlightsEnabled } from '../terminal/highlights'
import { defaultLocalShell, localShellError, localShells, setDefaultLocalShell } from '../terminal/shells'
import { shellIcon } from './shellIcon'
import AppCombobox from './ui/AppCombobox.vue'
import AppSelect from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ColorSwatch from './ui/ColorSwatch.vue'
import HighlightRules from './HighlightRules.vue'

const { family, size, setColor, resetColors, customized, error } = useTerminalPreferences()
const highlightOpen = shallowRef(false)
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
const ansi = computed(() => {
  const labels = [t('黑'), t('红'), t('绿'), t('黄'), t('蓝'), t('紫'), t('青'), t('白')]
  return ansiKeys.map((name, i) => ({ name, label: t('{0}{1}色', i >= 8 ? t('亮') : '', labels[i % 8]) }))
})
const font = shallowRef(family.value)
const candidates = [
  'Cascadia Mono', 'Cascadia Code', 'Consolas', 'JetBrains Mono', 'Fira Code', 'Source Code Pro',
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
watch(font, (value) => (family.value = value))
watch(family, (value) => {
  if (value !== parseFont(font.value)) font.value = value
})
const preview = computed(() => ({
  ...terminalFont.value,
  fontSize: terminalFont.value.fontSize + 'px',
  backgroundColor: terminalColors.value.background,
  color: terminalColors.value.foreground,
}))
</script>

<template>
  <div class="terminal-settings">
    <div class="pref-card">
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
        />
        <div class="field">
          {{ t('终端字号') }}
          <div class="stepper">
            <AppTooltip :text="t('减小字号')">
              <button class="icon-btn" :aria-label="t('减小字号')" :disabled="size <= minSize" @click="size--">
                <Minus />
              </button>
            </AppTooltip>
            <output>{{ size }}</output>
            <AppTooltip :text="t('增大字号')">
              <button class="icon-btn" :aria-label="t('增大字号')" :disabled="size >= maxSize" @click="size++">
                <Plus />
              </button>
            </AppTooltip>
          </div>
        </div>
      </div>
      <p v-if="missing" class="warning" role="status">{{ t('字体不可用，已回退到默认等宽字体') }}</p>
      <div v-if="shellOptions.length > 1" class="form">
        <AppSelect
          v-model="selectedShell"
          :label="t('默认本地终端')"
          :items="shellOptions"
        />
      </div>
    </div>
    <div class="highlight-card">
      <div class="highlight-row">
        <span class="highlight-label">
          {{ t('关键词高亮') }}
          <small class="highlight-meta">
            {{ highlightsEnabled ? t('已启用 · {0} 条', enabledHighlightCount) : t('已关闭') }}
          </small>
        </span>
        <button type="button" class="button compact-btn" @click="highlightOpen = true">
          <Highlighter :size="14" aria-hidden="true" />
          {{ t('管理规则') }}
        </button>
      </div>
    </div>
    <div class="pref-card colors">
      <div class="heading">
        {{ activeTheme === 'dark' ? t('深色方案') : t('浅色方案') }}
        <button class="text-action" :disabled="!customized" @click="resetColors">
          <RotateCcw :size="14" />{{ t('恢复默认配色') }}
        </button>
      </div>
      <div class="basic">
        <div v-for="[key, label] in base" :key="key" class="color">
          <ColorSwatch :color="terminalColors[key].slice(0, 7)" :label="label" @change="setColor(key, $event)" />
          {{ label }}
        </div>
      </div>
      <div class="ansi" role="group" :aria-label="t('ANSI 颜色')">
        <ColorSwatch
          v-for="{ name, label } in ansi"
          :key="name"
          :color="terminalColors[name]"
          :label="'ANSI ' + label"
          @change="setColor(name, $event)"
        />
      </div>
    </div>
    <p v-if="error || localShellError" class="warning" role="alert">{{ error || localShellError }}</p>
  </div>
  <HighlightRules :open="highlightOpen" @close="highlightOpen = false" />
</template>

<style scoped>
.terminal-settings,
.colors {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
}
.pref-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  padding: 16px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.preview {
  display: grid;
  align-content: center;
  height: 110px;
  padding: 0 16px;
  border-radius: var(--control-radius);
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
.stepper,
.heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.stepper {
  padding-inline: 3px;
  height: var(--control-height);
  font-size: 14px;
  background: var(--field-surface);
  color: var(--ink);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  font-variant-numeric: tabular-nums;
}
.colors {
  gap: 12px;
}
.heading {
  font-weight: 600;
}
.heading button {
  height: 28px;
  font-size: 13px;
  font-weight: 400;
  color: var(--muted);
  gap: 6px;
  border-radius: 6px;
}
.heading button:enabled:hover {
  color: var(--accent);
}
.basic,
.ansi {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 9px;
}
.color {
  display: grid;
  grid-template-columns: 26px 1fr;
  gap: 9px;
  align-items: center;
  font-size: 13px;
  color: var(--label);
}
.ansi {
  grid-template-columns: repeat(8, 1fr);
  padding: 4px 0;
}
.highlight-card {
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
  padding: 8px 14px;
}
.highlight-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 36px;
}
.highlight-label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  color: var(--ink);
}
.highlight-meta {
  font-size: 12px;
  color: var(--muted);
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  font-size: 13px;
}
</style>
