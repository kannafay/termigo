<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef } from 'vue'
import { ArrowRight, Server, ServerOff } from 'lucide-vue-next'
import { formatTarget, parseTarget } from '../composables/useHosts'
import { hostIconColorStyle } from '../hosts/appearance'
import { hostIconComponent } from './hostAppearance'
import type { Host } from '../desktop'
import { message, rawMessage } from '../errors'
import ScrollArea from './ui/ScrollArea.vue'

const { hosts } = defineProps<{ hosts: Host[] }>()
const emit = defineEmits<{ choose: [host: Host] }>()
const input = useTemplateRef('input')
defineExpose({ focus: () => input.value?.focus({ preventScroll: true }) })
const target = shallowRef('')
const error = shallowRef('')
const matches = computed(() => {
  const query = target.value.trim().toLowerCase()
  return hosts.filter((host) =>
    [host.name, host.group, formatTarget(host)].some((s) => s.toLowerCase().includes(query)),
  )
})

function connect() {
  try {
    emit('choose', parseTarget(target.value))
  } catch (e) {
    error.value = rawMessage(e)
    input.value?.focus()
  }
}
</script>

<template>
  <section class="picker" :aria-label="t('选择远程主机')">
    <h2><Server />{{ t('远程') }}</h2>
    <form class="form" @submit.prevent="connect">
      <input
        ref="input"
        v-model="target"
        :aria-label="t('搜索主机或输入 SFTP 地址')"
        :placeholder="t('主机名或 用户名@主机:端口')"
        autocomplete="off"
        spellcheck="false"
        :aria-invalid="!!error"
        @input="error = ''"
      />
      <button class="icon-btn" type="submit" :aria-label="t('连接 SFTP')" :disabled="!target.trim()">
        <ArrowRight />
      </button>
    </form>
    <p v-if="error" class="warning" role="alert">{{ message(error) }}</p>
    <ScrollArea fade padding="4px 12px">
      <div v-if="matches.length">
        <button
          v-for="host in matches"
          :key="host.id"
          class="target"
          :aria-label="t('打开 SFTP {0} {1}', host.name, formatTarget(host))"
          @click="emit('choose', host)"
        >
          <component :is="hostIconComponent(host.icon)" :style="hostIconColorStyle(host.color, host.icon)" />
          <span class="truncate">{{ host.name }}</span>
          <small class="truncate">{{ formatTarget(host, false) }}</small>
        </button>
      </div>
      <div v-else class="empty">
        <ServerOff :size="26" />
        {{ target.trim() ? t('没有匹配的已保存主机') : t('输入地址连接远程主机') }}
      </div>
    </ScrollArea>
  </section>
</template>

<style scoped>
.picker {
  display: flex;
  flex-direction: column;
  min-height: 0;
  gap: 10px;
  padding-top: 14px;
}
h2 {
  display: flex;
  align-items: center;
  height: 28px;
  flex: none;
  gap: 8px;
  font-weight: 600;
}
h2,
.form,
.warning {
  margin-inline: 14px;
}
h2 svg,
.target svg {
  color: var(--accent);
}
.form {
  position: relative;
}
.form input {
  font-size: 13px;
  padding-right: 36px;
  background: var(--quick);
}
.form .icon-btn {
  position: absolute;
  top: 4px;
  right: 4px;
  color: var(--accent);
}
.scroll-area {
  flex: 1;
}
.target {
  width: 100%;
  padding: 6px 10px;
  border-radius: var(--control-radius);
  display: grid;
  align-items: center;
  text-align: left;
  grid-template-columns: 20px minmax(0, 1fr);
  column-gap: 8px;
  font-size: 13px;
  font-weight: 550;
}
.target:hover {
  background: var(--hover);
}
.target svg {
  grid-row: span 2;
}
.target small,
.empty {
  color: var(--muted);
  font-size: 12px;
  font-weight: 400;
}
.empty {
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 10px;
  padding-block: 18px;
}
</style>
