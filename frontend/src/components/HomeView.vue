<script setup lang="ts">
import { t } from '../i18n.ts'
import { shortcutLabel } from '../shortcuts'
import { computed, shallowRef, useId, useTemplateRef } from 'vue'
import { ArrowRight, ChevronDown, FolderOpen, History, Plus, SquareTerminal, Terminal } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { message, rawMessage } from '../errors'
import { parseTarget } from '../composables/useHosts'
import { defaultLocalShell, localShells } from '../terminal/shells'
import { shellIcon } from './shellIcon'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const emit = defineEmits<{
  connect: [target: Host]
  files: [target: Host | null]
  create: [prefill?: Host]
  local: [shell?: string]
  recent: []
}>()
const shellActions = computed(() =>
  localShells.value.map((shell) => ({
    label: shell.name,
    icon: shellIcon(shell.id, shell.name),
    checked: shell.id === defaultLocalShell.value.id,
    run: () => emit('local', shell.id),
  })),
)
const quick = useTemplateRef('quick')
const target = shallowRef('')
const error = shallowRef('')
const errorId = useId()

function connect(files = false) {
  if (!target.value.trim()) return files ? emit('files', null) : quick.value?.focus()
  error.value = ''
  try {
    const host = parseTarget(target.value)
    if (files) emit('files', host)
    else emit('connect', host)
  } catch (e) {
    error.value = rawMessage(e)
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
defineExpose({ focus: () => quick.value?.focus(), create })
</script>

<template>
  <ScrollArea class="home-scroll" padding="0">
    <section class="homeview">
      <div class="intro">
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
        <h1>{{ t('快速连接') }}</h1>
      </div>
      <form class="quick input-group" :class="{ invalid: error }" @submit.prevent="connect()">
        <label @pointerdown.left.self.prevent="quick?.focus()">
          <Terminal class="prompt" :size="21" />
          <input
            ref="quick"
            v-model="target"
            :aria-label="t('快速连接地址')"
            :aria-invalid="!!error"
            :aria-describedby="error ? errorId : undefined"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('用户名@主机地址:端口')"
            @input="error = ''"
          />
          <kbd v-if="!target && shortcutLabel('quick')">{{ shortcutLabel('quick', ' ') }}</kbd>
        </label>
        <AppTooltip :text="t('最近连接')">
          <button class="icon-btn recent" :aria-label="t('最近连接')" type="button" @click="emit('recent')">
            <History />
          </button>
        </AppTooltip>
        <button class="connect" :aria-label="t('连接')" type="submit">
          <ArrowRight :size="20" />
        </button>
      </form>
      <div>
        <p :id="errorId" class="warning" role="alert">{{ message(error) }}</p>
        <div class="shortcuts">
          <button class="text-action" @click="create">
            <Plus />
            {{ t('新建主机') }}
            <kbd v-if="shortcutLabel('newHost')">{{ shortcutLabel('newHost', ' ') }}</kbd>
          </button>
          <div class="local-action" :class="{ single: localShells.length <= 1 }">
            <button class="text-action local-primary" @click="$emit('local')">
              <SquareTerminal />
              {{ t('本地终端') }}
              <kbd v-if="shortcutLabel('local')">{{ shortcutLabel('local', ' ') }}</kbd>
            </button>
            <ActionMenu
              v-if="localShells.length > 1"
              :label="t('选择本地终端')"
              align="start"
              tooltip-side="bottom"
              :items="shellActions"
            >
              <template #trigger>
                <button type="button" class="icon-btn shell-more" :aria-label="t('选择本地终端')">
                  <ChevronDown :size="14" />
                </button>
              </template>
            </ActionMenu>
          </div>
          <button class="text-action" @click="connect(true)">
            <FolderOpen />
            SFTP
          </button>
        </div>
      </div>
    </section>
  </ScrollArea>
</template>

<style scoped>
.home-scroll {
  height: 100%;
}
.homeview {
  container-type: inline-size;
  display: grid;
  grid-template-columns: min(544px, 86%);
  grid-template-rows: 11fr auto 9fr;
  justify-content: center;
  text-align: center;
}
.intro {
  isolation: isolate;
  /* Let the illustration shrink to its grid row before the workspace scrolls. */
  contain: size;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  min-height: 0;
  padding-top: 8vh;
}
.art {
  height: min(25vh, 200px);
  position: relative;
  display: grid;
  place-items: center;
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
  height: 52px;
  gap: 13px;
  padding: 7px 8px 7px 18px;
  border-radius: 13px;
  border: 1px solid var(--input-border);
  background: var(--quick);
}
.quick:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.quick.invalid {
  border-color: var(--error);
  box-shadow: 0 0 0 1px var(--error);
}
.warning {
  line-height: 22px;
  min-height: 1lh;
  word-break: keep-all;
  text-wrap: balance;
}
.prompt {
  color: var(--accent);
}
.quick input {
  font: 15px var(--mono);
}
.quick input::placeholder {
  font: 14px var(--font);
  color: var(--placeholder);
}
.recent {
  margin-inline: -4px;
}
.connect {
  width: 38px;
  height: var(--control-height);
  display: grid;
  place-items: center;
  border-radius: var(--control-radius);
  background: var(--accent-fill);
  color: var(--accent-ink);
}
.connect:hover {
  background: var(--accent-fill-hover);
}
.connect:focus-visible {
  outline-color: var(--accent-ink);
  outline-offset: -4px;
}
.shortcuts {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 18px;
}
.local-action {
  display: inline-flex;
  align-items: center;
  height: var(--control-height);
  border-radius: var(--control-radius);
}
.local-action:not(.single):is(:hover, :has([data-state='open'])) {
  background: var(--hover);
}
.shortcuts .text-action {
  height: var(--control-height);
  border-radius: var(--control-radius);
  padding-inline: 10px;
  color: var(--action-ink);
}
.shortcuts .text-action svg {
  color: var(--action-icon);
}
.shortcuts .text-action:hover {
  background: var(--hover);
  color: var(--strong);
}
.local-action:not(.single) .local-primary,
.local-action:not(.single) .shell-more {
  position: relative;
  height: 100%;
}
.local-action:not(.single) .local-primary:focus-visible,
.local-action:not(.single) .shell-more:focus-visible {
  z-index: 1;
}
.local-action:not(.single) .local-primary {
  border-radius: var(--control-radius) 0 0 var(--control-radius);
  padding-inline: 10px 8px;
}
.shell-more {
  width: 24px;
  border-radius: 0 var(--control-radius) var(--control-radius) 0;
}
.local-action:not(.single) .local-primary:enabled:hover,
.local-action:not(.single) .shell-more:enabled:hover,
.local-action:not(.single) .shell-more[data-state='open'] {
  background: var(--control-hover);
}
.shell-more[data-state='open'] svg {
  transform: rotate(180deg);
}
.shortcuts kbd {
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
}
@container (max-width: 550px) {
  .shortcuts kbd {
    display: none;
  }
}
@container (max-width: 400px) {
  .quick kbd {
    display: none;
  }
  .quick {
    padding-left: 10px;
    gap: 7px;
  }
  .shortcuts,
  .shortcuts .text-action {
    gap: 6px;
  }
  .shortcuts .text-action {
    padding-inline: 5px;
    white-space: nowrap;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .local-action {
    transition: background-color 130ms var(--ease);
  }
  .shell-more svg {
    transition: transform 140ms var(--ease);
  }
  .art {
    transition:
      opacity 220ms var(--ease),
      translate 330ms var(--settle);
  }
  .art::before {
    transition: scale 200ms var(--focus-ease);
  }
  .homeview:has(.quick:focus-within) .art::before {
    scale: 1.14;
  }
  .warning {
    transition:
      opacity 150ms var(--ease),
      translate 180ms var(--ease);
  }
  @starting-style {
    .art {
      opacity: 0.45;
      translate: 0 12px;
    }
    .warning {
      opacity: 0;
      translate: 0 -3px;
    }
  }
}
</style>
