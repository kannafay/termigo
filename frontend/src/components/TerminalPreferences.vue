<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { Minus, Plus, RotateCcw, Type } from 'lucide-vue-next'
import { activeTheme } from '../appearance'
import { ansiKeys } from '../terminal/palette'
import { maxSize, minSize, parseFont, terminalColors, terminalFont, useTerminalPreferences } from '../terminal/preferences'
import AppCombobox from './ui/AppCombobox.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ColorSwatch from './ui/ColorSwatch.vue'

const { family, size, setColor, resetColors, customized, error } = useTerminalPreferences()
const base = [
  ['foreground', '文字'], ['background', '背景'], ['cursor', '光标'], ['selectionBackground', '选区'],
] as const
const labels = ['黑', '红', '绿', '黄', '蓝', '紫', '青', '白']
const ansi = ansiKeys.map((name, i) => ({ name, label: (i >= 8 ? '亮' : '') + labels[i % 8] + '色' }))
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
    <div class="preview" :style="preview" aria-label="终端预览">
      <div><span :style="{ color: terminalColors.green }">termigo</span> <span :style="{ color: terminalColors.blue }">~/project</span> $ git status</div>
      <div><span :style="{ color: terminalColors.yellow }"> M </span><span :style="{ backgroundColor: terminalColors.selectionBackground }">src/main.ts</span></div>
      <div>$ <span class="cursor" :style="{ backgroundColor: terminalColors.cursor }"></span></div>
    </div>
    <div class="typography form">
      <AppCombobox
        v-model="font"
        label="终端字体"
        placeholder="默认等宽字体"
        empty-label="默认等宽字体"
        custom-label="使用"
        :items="fonts"
        :maxlength="80"
        :icon="Type"
      />
      <div class="field">
        终端字号
        <div class="stepper">
          <AppTooltip text="减小字号">
            <button class="icon-btn" aria-label="减小字号" :disabled="size <= minSize" @click="size--">
              <Minus />
            </button>
          </AppTooltip>
          <output>{{ size }}</output>
          <AppTooltip text="增大字号">
            <button class="icon-btn" aria-label="增大字号" :disabled="size >= maxSize" @click="size++">
              <Plus />
            </button>
          </AppTooltip>
        </div>
      </div>
    </div>
    <p v-if="missing" class="warning" role="status">字体不可用，已回退到默认等宽字体</p>
    <div class="colors">
      <div class="heading">
        {{ activeTheme === 'dark' ? '深色方案' : '浅色方案' }}
        <button class="text-action" :disabled="!customized" @click="resetColors">
          <RotateCcw :size="14" />恢复默认配色
        </button>
      </div>
      <div class="basic">
        <div v-for="[key, label] in base" :key="key" class="color">
          <ColorSwatch :color="terminalColors[key].slice(0, 7)" :label="label" @change="setColor(key, $event)" />
          {{ label }}
        </div>
      </div>
      <div class="ansi" role="group" aria-label="ANSI 颜色">
        <ColorSwatch
          v-for="{ name, label } in ansi"
          :key="name"
          :color="terminalColors[name]"
          :label="'ANSI ' + label"
          @change="setColor(name, $event)"
        />
      </div>
    </div>
    <p v-if="error" class="warning" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.terminal-settings,
.colors {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--field-gap);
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
  border-top: 1px solid var(--separator);
  padding-top: 10px;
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
</style>
