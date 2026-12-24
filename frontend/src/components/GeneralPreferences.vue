<script setup lang="ts">
import { language, languages, t } from '../i18n.ts'
import { onMounted, shallowRef } from 'vue'
import { Check, Copy, LockKeyhole, LockKeyholeOpen } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Hosts, type Profile } from '../desktop'
import { useErrorMessage } from '../errors'
import { recoverDrafts } from '../composables/useDraftRecovery'
import { themeMode, themeOptions } from '../appearance'
import SegmentedControl from './ui/SegmentedControl.vue'
import VaultDialog from './VaultDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'

defineProps<{ profile: Profile }>()
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const copied = shallowRef(false)
const error = useErrorMessage()
const vault = shallowRef('')
const unlock = shallowRef(false)
onMounted(async () => {
  try {
    vault.value = await Hosts.VaultState()
  } catch (e) {
    error.value = e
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
    error.value = e
  }
}

function toggleRecovery(enabled: boolean) {
  try {
    localStorage.setItem('recoverDrafts', String(enabled))
    recoverDrafts.value = enabled
  } catch {
    error.value = '未能保存恢复副本，请检查凭据库和本地空间'
  }
}

async function copyPath(path: string) {
  error.value = ''
  copied.value = false
  try {
    await Clipboard.SetText(path)
    copied.value = true
  } catch (e) {
    error.value = e
  }
}
</script>

<template>
  <div class="general-prefs">
    <div class="pref-group">
      <div class="pref">
        <span class="pref-label">{{ t('语言') }}</span>
        <SegmentedControl v-model="language" class="theme" :label="t('语言')" :items="languages" />
      </div>
      <div class="pref">
        <span class="pref-label">{{ t('外观主题') }}</span>
        <SegmentedControl v-model="themeMode" class="theme" :label="t('外观主题')" :items="themeOptions" />
      </div>
    </div>

    <div class="pref-group">
      <div class="pref">
        <span class="pref-label">{{ t('已保存凭据的主机断线重连') }}</span>
        <AppTooltip :text="t('自动尝试最多 3 次，重连后开启新会话')" side="left">
          <AppSwitch v-model="autoReconnect" :aria-label="t('已保存凭据的主机断线重连')" />
        </AppTooltip>
      </div>
      <div class="pref">
        <span class="pref-label">{{ t('凭据库') }}</span>
        <button type="button" class="button compact-btn" :disabled="!vault" @click="toggleVault">
          <component :is="vault === 'locked' ? LockKeyholeOpen : LockKeyhole" :size="14" aria-hidden="true" />
          {{ vault === 'open' ? t('锁定') : vault === 'new' ? t('设置主密码') : t('解锁') }}
        </button>
      </div>
      <div class="pref">
        <span class="pref-label">{{ t('加密草稿恢复') }}</span>
        <AppTooltip :text="t('解锁后在本地保留加密副本，重新打开同一文件可恢复')" side="left">
          <AppSwitch
            :model-value="recoverDrafts"
            :aria-label="t('加密草稿恢复')"
            :disabled="vault !== 'open' && !recoverDrafts"
            @update:model-value="toggleRecovery"
          />
        </AppTooltip>
      </div>
    </div>

    <div class="pref-group">
      <div class="pref">
        <span class="pref-label">{{ t('运行模式') }}</span>
        <span class="pref-value">{{ profile.portable ? t('便携模式') : t('标准模式') }}</span>
      </div>
      <div class="pref path-row">
        <div class="path-head">
          <span class="pref-label">{{ t('数据目录') }}</span>
          <AppTooltip :text="copied ? t('已复制') : t('复制路径')" side="left">
            <button type="button" class="icon-btn" :aria-label="t('复制路径')" @click="copyPath(profile.directory)">
              <Check v-if="copied" />
              <Copy v-else />
            </button>
          </AppTooltip>
          <span class="sr-only" role="status">{{ copied ? t('已复制路径') : '' }}</span>
        </div>
        <p class="path">{{ profile.directory }}</p>
      </div>
    </div>

    <p v-if="error" class="warning" role="alert">{{ error }}</p>
  </div>
  <VaultDialog :open="unlock" :create="vault === 'new'" @unlocked="unlocked" @close="unlock = false" />
</template>

<style scoped>
.general-prefs {
  display: grid;
  align-content: start;
  gap: 14px;
}
.pref-group {
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
  overflow: hidden;
}
.pref {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 50px;
  padding: 8px 16px;
}
.pref + .pref {
  border-top: 1px solid var(--separator);
}
.pref-label {
  color: var(--ink);
  font-size: 13.5px;
  line-height: 1.3;
}
.pref-value {
  color: var(--muted);
  font-size: 13px;
}
.theme {
  width: min(272px, 64%);
  flex: none;
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  font-size: 13px;
}
.path-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-content: stretch;
  align-items: stretch;
  gap: 8px;
  padding-block: 10px 14px;
}
.path-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.path {
  padding: 9px 12px;
  background: var(--segment-track);
  border: 1px solid var(--separator);
  color: var(--label);
  border-radius: var(--control-radius);
  font: 12.5px/1.5 var(--mono);
  overflow-wrap: anywhere;
  user-select: text;
  margin: 0;
}
</style>
