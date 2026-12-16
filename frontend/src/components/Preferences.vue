<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { Check, Copy, LockKeyhole, LockKeyholeOpen, Minus, Plus } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Hosts, message, type Profile } from '../desktop'
import { themeMode, themeOptions } from '../appearance'
import SegmentedControl from './ui/SegmentedControl.vue'
import VaultDialog from './VaultDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'

defineProps<{ profile: Profile }>()
const size = defineModel<number>('size', { required: true })
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const copied = shallowRef(false)
const error = shallowRef('')
const vault = shallowRef('')
const unlock = shallowRef(false)
onMounted(async () => {
  try {
    vault.value = await Hosts.VaultState()
  } catch (e) {
    error.value = message(e)
  }
})

function unlocked() {
  vault.value = 'open'
  unlock.value = false
}

async function toggleVault() {
  if (vault.value !== 'open') {
    unlock.value = true
    return
  }
  try {
    await Hosts.LockVault()
    vault.value = 'locked'
  } catch (e) {
    error.value = message(e)
  }
}

async function copyPath(path: string) {
  error.value = ''
  copied.value = false
  try {
    await Clipboard.SetText(path)
    copied.value = true
  } catch (e) {
    error.value = message(e)
  }
}
</script>

<template>
  <div class="pref">
    <span>外观主题</span>
    <SegmentedControl v-model="themeMode" class="theme" label="外观主题" :items="themeOptions" />
  </div>
  <div class="pref">
    <span>终端字号</span>
    <AppTooltip text="减小字号" side="left">
      <button class="icon-btn" aria-label="减小字号" :disabled="size <= 11" @click="size--">
        <Minus />
      </button>
    </AppTooltip>
    <output>{{ size }}</output>
    <AppTooltip text="增大字号" side="right">
      <button class="icon-btn" aria-label="增大字号" :disabled="size >= 24" @click="size++">
        <Plus />
      </button>
    </AppTooltip>
  </div>
  <div class="pref">
    <span>已保存凭据的主机断线重连</span>
    <AppTooltip text="自动尝试最多 3 次，重连后开启新会话" side="left">
      <AppSwitch v-model="autoReconnect" aria-label="已保存凭据的主机断线重连" />
    </AppTooltip>
  </div>
  <div class="pref">
    <span>凭据库</span>
    <button class="button" :disabled="!vault" @click="toggleVault">
      <component :is="vault === 'locked' ? LockKeyholeOpen : LockKeyhole" :size="14" aria-hidden="true" />
      {{ vault === 'open' ? '锁定' : vault === 'new' ? '设置主密码' : '解锁' }}
    </button>
  </div>
  <div class="pref">
    <span>运行模式</span>
    {{ profile.portable ? '便携模式' : '标准模式' }}
  </div>
  <div class="pref">
    <span>数据目录</span>
    <AppTooltip :text="copied ? '已复制' : '复制路径'" side="left">
      <button class="icon-btn" aria-label="复制路径" @click="copyPath(profile.directory)">
        <Check v-if="copied" />
        <Copy v-else />
      </button>
    </AppTooltip>
    <span class="sr-only" role="status">{{ copied ? '已复制路径' : '' }}</span>
  </div>
  <p class="path">{{ profile.directory }}</p>
  <p v-if="error" class="warning" role="alert">{{ error }}</p>
  <div class="pref">
    <span>Termigo</span>
    {{ profile.version === 'dev' ? '开发版' : 'v' + profile.version }}
  </div>
  <VaultDialog v-if="unlock" :create="vault === 'new'" @unlocked="unlocked" @close="unlock = false" />
</template>

<style scoped>
.pref {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 48px;
}
.theme {
  width: min(228px, 70%);
}
.pref > span {
  flex: 1;
  color: var(--muted);
}
.path {
  padding: 10px 12px;
  background: var(--input);
  color: var(--ink);
  border-radius: var(--control-radius);
  font: 13px/1.5 var(--mono);
  overflow-wrap: anywhere;
  user-select: text;
  margin: 4px 0 8px;
}
</style>
