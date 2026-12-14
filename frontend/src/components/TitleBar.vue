<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from 'vue'
import { Window } from '@wailsio/runtime'
import { House, Minus, PanelLeft, Plus, Square, SquareTerminal, Terminal, X } from 'lucide-vue-next'
import type { Tab } from '../composables/useTabs'

const props = defineProps<{ tabs: Tab[]; active: number; sidebar: boolean }>()
defineEmits<{ select: [key: number]; close: [key: number]; local: []; toggle: [] }>()
const list = useTemplateRef('list')
// Wails serves these URLs directly from the Windows icon group.
const iconURL = (size: number) => `/icons/${size}/termigo.png`
watch(
  () => props.active,
  async () => {
    await nextTick()
    list.value?.querySelector('[aria-current="page"]')?.scrollIntoView({ inline: 'nearest' })
  },
)
</script>

<template>
  <header class="titlebar">
    <div class="brand" :class="{ compact: !sidebar }">
      <picture v-if="sidebar" class="logo">
        <source media="(min-resolution: 1.75dppx)" :srcset="iconURL(256)" />
        <source media="(min-resolution: 1.5dppx)" :srcset="iconURL(128)" />
        <source media="(min-resolution: 1.25dppx)" :srcset="iconURL(56)" />
        <img :src="iconURL(84)" width="28" height="28" alt="" draggable="false" />
      </picture>
      <strong v-if="sidebar">Termigo</strong>
      <button class="icon-btn" title="切换主机栏 (Ctrl+B)" @click="$emit('toggle')"><PanelLeft /></button>
    </div>
    <nav ref="list" aria-label="标签页" @wheel.prevent="list?.scrollBy({ left: $event.deltaY })">
      <button class="tab home" :aria-current="active === 0 ? 'page' : undefined" @click="$emit('select', 0)">
        <House /> 工作台
      </button>
      <div
        v-for="tab in tabs"
        :key="tab.key"
        class="tab"
        :aria-current="active === tab.key ? 'page' : undefined"
        @auxclick.middle="$emit('close', tab.key)"
      >
        <button class="tab-name" :title="tab.title" @click="$emit('select', tab.key)">
          <component :is="tab.host ? SquareTerminal : Terminal" /><span class="truncate">{{
            tab.title
          }}</span>
        </button>
        <button class="icon-btn" :aria-label="'关闭 ' + tab.title" @click="$emit('close', tab.key)">
          <X />
        </button>
      </div>
    </nav>
    <button class="icon-btn" title="打开本地终端 (Ctrl+T)" @click="$emit('local')">
      <Plus :size="18" />
    </button>
    <div class="grow min-w-10" />
    <div class="window-buttons">
      <button title="最小化" @click="Window.Minimise()"><Minus :size="16" /></button>
      <button title="最大化 / 还原" @click="Window.ToggleMaximise()"><Square :size="13" /></button>
      <button title="关闭窗口" @click="Window.Close()"><X :size="17" /></button>
    </div>
  </header>
</template>

<style scoped>
.titlebar,
.brand,
nav,
.tab,
.window-buttons,
.tab-name,
.logo {
  display: flex;
  align-items: center;
}
.titlebar {
  height: 48px;
  background: var(--bar);
  --wails-draggable: drag;
}
.brand {
  width: var(--rail);
  flex: none;
  gap: 10px;
  padding: 0 14px 0 19px;
}
.brand.compact {
  width: 56px;
  padding: 0 12px;
}
.brand strong {
  font-size: 17px;
  letter-spacing: -0.45px;
  line-height: 1;
  flex: 1;
}
.logo {
  flex: none;
}
nav {
  --tab-radius: 9px;
  height: 100%;
  align-items: end;
  padding-inline-end: var(--tab-radius);
  scroll-padding-inline: var(--tab-radius);
  overflow-x: auto;
  scrollbar-width: none;
  --wails-draggable: no-drag;
}
.brand.compact + nav {
  margin-inline-start: calc(-1 * var(--tab-radius));
  padding-inline-start: var(--tab-radius);
}
.tab {
  height: 41px;
  flex: none;
  padding: 0 7px 2px 15px;
  gap: 12px;
  border-radius: var(--tab-radius) var(--tab-radius) 0 0;
  color: var(--muted);
  min-width: 152px;
  max-width: 206px;
  font-size: 13px;
}
.tab:not([aria-current]):hover {
  background: #ffffff07;
  color: white;
}
.tab[aria-current] {
  position: relative;
  z-index: 1;
  color: #f5f5fb;
  background: var(--canvas);
}
.tab[aria-current]::before,
.tab[aria-current]::after {
  content: '';
  position: absolute;
  bottom: 0;
  width: var(--tab-radius);
  height: var(--tab-radius);
  pointer-events: none;
  background: radial-gradient(
    100% 100% at top right,
    transparent calc(100% - 0.5px),
    var(--canvas) calc(100% + 0.5px)
  );
}
.tab[aria-current]::before {
  right: 100%;
  transform: scaleX(-1);
}
.tab[aria-current]::after {
  left: 100%;
}
.tab[aria-current] :deep(svg:first-child) {
  color: var(--accent);
}
.tab-name {
  height: 100%;
  min-width: 0;
  gap: 9px;
  flex: 1;
}
.tab .icon-btn {
  width: 22px;
  height: 22px;
}
.tab .icon-btn svg {
  width: 14px;
  color: var(--muted);
}
.home {
  padding: 0 36px 2px 30px;
  gap: 10px;
  font-weight: 500;
  justify-content: center;
  min-width: 130px;
}
.window-buttons {
  margin-left: 14px;
  color: #c3c5d1;
  height: 100%;
}
.window-buttons button {
  display: grid;
  place-items: center;
  width: 46px;
  height: 100%;
}
.window-buttons button:hover {
  background: #ffffff12;
}
.window-buttons button:last-child:hover {
  background: #c63448;
  color: white;
}
</style>
