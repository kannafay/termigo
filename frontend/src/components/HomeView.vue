<script setup lang="ts">
import { shallowRef, useTemplateRef } from 'vue'
import { ArrowRight, Plus, SquareTerminal, Terminal } from 'lucide-vue-next'
import { message, type Host } from '../desktop'
import { parseTarget } from '../composables/useHosts'

const emit = defineEmits<{ connect: [target: Host]; create: [prefill?: Host]; local: [] }>()
const quick = useTemplateRef('quick')
const target = shallowRef('')
const error = shallowRef('')

function connect() {
  if (!target.value.trim()) return quick.value?.focus()
  try {
    emit('connect', parseTarget(target.value))
  } catch (e) {
    error.value = message(e)
    quick.value?.focus()
  }
}
function create() {
  let prefill: Host | undefined
  if (target.value.trim()) {
    try {
      prefill = parseTarget(target.value)
    } catch {
      /* Start a blank form for unfinished addresses. */
    }
  }
  emit('create', prefill)
}
defineExpose({ focus: () => quick.value?.focus() })
</script>

<template>
  <section class="homeview">
    <div class="launch">
      <div class="art" aria-hidden="true">
        <svg viewBox="0 0 500 210" fill="none">
          <defs>
            <linearGradient id="trail">
              <stop stop-color="#907ae8" />
              <stop offset="1" stop-color="#66c9f4" />
            </linearGradient>
          </defs>
          <g stroke="url(#trail)" stroke-width="1">
            <ellipse cx="250" cy="112" rx="189" ry="55" transform="rotate(-12 250 112)" opacity=".2" />
            <ellipse cx="250" cy="113" rx="158" ry="65" transform="rotate(18 250 113)" opacity=".14" />
          </g>
          <circle cx="68" cy="137" r="3.2" fill="#b59aff" />
          <circle cx="394" cy="161" r="3" fill="#8270b9" />
          <circle cx="127" cy="47" r="2" fill="#8881ce" />
          <path d="M366 31q0 9-9 10 9 1 9 10 1-9 10-10-9-1-10-10" fill="#a698ff" />
          <path d="M152 141q0 7-7 8 7 1 7 8 1-7 8-8-7-1-8-8" fill="#7cdde1" />
          <circle cx="433" cy="63" r="3" fill="#70c2eb" />
        </svg>
        <img src="../assets/termigo-workspace.webp" alt="" draggable="false" />
      </div>
      <h1>快速连接</h1>
      <form class="quick" @submit.prevent="connect">
        <Terminal class="prompt" :size="21" />
        <input
          ref="quick"
          v-model="target"
          aria-label="快速连接地址"
          autocomplete="off"
          spellcheck="false"
          placeholder="用户名@主机地址:端口"
          @input="error = ''"
        />
        <kbd v-if="!target">Ctrl K</kbd>
        <button class="connect" title="连接" type="submit"><ArrowRight :size="20" /></button>
      </form>
      <p v-if="error" class="warning mt-2" role="alert">{{ error }}</p>
      <div class="shortcuts">
        <button @click="create"><Plus />新建主机 <kbd>Ctrl N</kbd></button>
        <button @click="$emit('local')"><SquareTerminal />本地终端 <kbd>Ctrl T</kbd></button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.homeview {
  height: 100%;
  display: grid;
  place-items: center;
  text-align: center;
  overflow: auto;
  background: radial-gradient(ellipse 48% 40% at 50% 36%, #7350de0e, transparent 90%);
}
.launch {
  isolation: isolate;
  width: min(544px, 86%);
  padding-bottom: clamp(24px, 10vh, 92px);
}
.art {
  height: clamp(138px, 25vh, 200px);
  position: relative;
  display: grid;
  place-items: center;
}
.art::before {
  content: '';
  position: absolute;
  inset: -20% 0;
  z-index: -1;
  pointer-events: none;
  background: radial-gradient(ellipse 38% 50%, #8562ff26, transparent);
}
.art svg,
.art img {
  position: absolute;
  height: 100%;
  max-width: 100%;
  object-fit: contain;
}
.art img {
  height: 84%;
  filter: drop-shadow(0 8px 18px #0b091743);
}
h1 {
  font-size: 22px;
  font-weight: 600;
  letter-spacing: 0.5px;
  margin: 4px 0 23px;
}
.quick {
  display: flex;
  align-items: center;
  gap: 13px;
  padding: 7px 8px 7px 18px;
  border-radius: 13px;
  border: 1px solid #424454;
  background: #262832;
  box-shadow:
    0 7px 20px #08091226,
    inset 0 1px #ffffff04;
}
.quick:focus-within {
  border-color: #9f89ff;
  box-shadow: 0 0 0 3px #9f89ff19;
}
.prompt {
  color: var(--accent);
}
.quick input {
  flex: 1;
  min-width: 0;
  outline: none;
  font:
    15px 'Cascadia Mono',
    'Microsoft YaHei UI',
    monospace;
  user-select: text;
}
.quick input::placeholder {
  font: 14px var(--font);
  color: #9fa1b3;
}
.connect {
  width: 38px;
  height: 36px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  background: #b39bff;
  color: #231643;
}
.connect:hover {
  background: #c9b9ff;
}
.shortcuts {
  display: flex;
  justify-content: center;
  gap: 18px;
  margin: 22px auto 0;
}
.shortcuts button {
  display: flex;
  align-items: center;
  gap: 8px;
  border-radius: 7px;
  padding: 8px 10px;
  color: #d1d0e1;
}
.shortcuts button svg {
  color: #aaaabd;
}
.shortcuts button:hover {
  background: var(--hover);
  color: white;
}
.shortcuts kbd {
  font-size: 11px;
}
</style>
