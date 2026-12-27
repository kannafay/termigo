<script lang="ts">
import { shallowRef } from 'vue'

type CoreKey = 'xray' | 'mihomo'
type DeletingCore = { core: CoreKey; displayName: string; version: string }

const PRERELEASE_STORAGE_KEY = 'termigo.proxyCorePrerelease'

// Keep in-flight core update/install state across Settings tab switches.
const checking = shallowRef<Record<CoreKey, boolean>>({ xray: false, mihomo: false })
const installing = shallowRef<Record<CoreKey, string>>({ xray: '', mihomo: '' })
const switching = shallowRef<Record<CoreKey, boolean>>({ xray: false, mihomo: false })
const errors = shallowRef<Record<CoreKey, string>>({ xray: '', mihomo: '' })
const checked = shallowRef<Record<CoreKey, boolean>>({ xray: false, mihomo: false })
const deletingBusy = shallowRef(false)
</script>

<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { ArrowDownToLine, LoaderCircle, RefreshCw, Trash2 } from 'lucide-vue-next'
import { message, type ProxyCoreState } from '../desktop'
import { t } from '../i18n'
import {
  checkProxyCoreUpdates,
  deleteProxyCoreVersion,
  installProxyCoreVersion,
  loadProxyCores,
  proxyCores,
  selectProxyCoreVersion,
} from '../proxy'
import { toast } from '../toast'
import AppSelect, { type SelectOption } from './ui/AppSelect.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

function loadPrereleasePref(): boolean {
  try {
    return localStorage.getItem(PRERELEASE_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

const includePrerelease = shallowRef(loadPrereleasePref())

const deletingTarget = shallowRef<DeletingCore | undefined>()
const deletingView = computed<DeletingCore | undefined>((prev) => deletingTarget.value ?? prev)

watch(includePrerelease, (val) => {
  try {
    localStorage.setItem(PRERELEASE_STORAGE_KEY, val ? '1' : '0')
  } catch {
    // Ignore restricted storage environments.
  }
})

onMounted(() => {
  includePrerelease.value = loadPrereleasePref()
  void loadProxyCores()
})

const coreList = computed<ProxyCoreState[]>(() => {
  const snap = proxyCores.value
  if (!snap) return []
  return [snap.xray, snap.mihomo]
})

const checkingAny = computed(() => checking.value.xray || checking.value.mihomo)
const installingAny = computed(() => !!installing.value.xray || !!installing.value.mihomo)
const switchingAny = computed(() => switching.value.xray || switching.value.mihomo)
const anyBusy = computed(() => checkingAny.value || installingAny.value || switchingAny.value || deletingBusy.value)

function coreKey(core: ProxyCoreState): CoreKey {
  return core.core === 'mihomo' ? 'mihomo' : 'xray'
}

function isCoreBusy(core: ProxyCoreState): boolean {
  const key = coreKey(core)
  return checking.value[key] || switching.value[key] || !!installing.value[key] || deletingBusy.value
}

function currentValue(core: ProxyCoreState): string {
  return core.usingBuiltin ? 'builtin' : `use:${core.selectedVersion}`
}

function formatAssetSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function versionOptions(core: ProxyCoreState): SelectOption[] {
  const installed = core.installedVersions ?? []
  const installedSet = new Set(installed)
  const releases = core.releases ?? []
  const releaseByVer = new Map(releases.map((rel) => [rel.version, rel]))

  const options: SelectOption[] = [
    {
      value: 'builtin',
      label: t('内置 ({0})', core.builtinVersion),
      detail: t('内置版本，无需外部程序'),
    },
  ]

  for (const ver of installed) {
    const rel = releaseByVer.get(ver)
    options.push({
      value: `use:${ver}`,
      label: ver,
      detail: rel?.prerelease ? t('已安装 · 预发布') : t('已安装'),
    })
  }

  for (const rel of releases) {
    if (installedSet.has(rel.version) || rel.version === core.builtinVersion) continue
    const parts = [
      rel.prerelease ? t('预发布') : '',
      t('下载并切换'),
      formatAssetSize(rel.assetSize),
    ].filter(Boolean)
    options.push({
      value: `install:${rel.version}`,
      label: rel.version,
      detail: parts.join(' · '),
    })
  }

  return options
}

function statusText(core: ProxyCoreState): string {
  const key = coreKey(core)
  if (installing.value[key]) return t('正在下载并校验 {0}…', installing.value[key])
  if (switching.value[key]) return t('正在切换内核版本…')
  if (checking.value[key]) return t('正在检查更新…')
  if (errors.value[key]) return errors.value[key]
  if (core.hasUpdate && core.latestVersion) {
    return t('发现新版本 {0} (当前 {1})', core.latestVersion, core.activeVersion)
  }
  if (checked.value[key]) return t('已是最新版本 · {0}', core.activeVersion)
  if (core.usingBuiltin) {
    const count = core.installedVersions?.length ?? 0
    return count > 0
      ? t('当前使用内置版本 · 已下载 {0} 个外部版本', count)
      : t('当前使用内置版本，可随时检查更新或切换版本')
  }
  return t('外部版本运行中 · 内置 {0} 可随时回退', core.builtinVersion)
}

function statusClass(core: ProxyCoreState) {
  const key = coreKey(core)
  const busy = !!installing.value[key] || switching.value[key] || checking.value[key]
  return {
    'has-error': !busy && !!errors.value[key],
    'has-update': !busy && !errors.value[key] && !!core.hasUpdate,
  }
}

async function checkAll(silent = false) {
  if (anyBusy.value) return
  checking.value = { xray: true, mihomo: true }
  errors.value = { xray: '', mihomo: '' }
  try {
    const snap = await checkProxyCoreUpdates('all', includePrerelease.value)
    checked.value = { xray: true, mihomo: true }
    if (!silent) {
      const updatable = [snap.xray, snap.mihomo].filter((c) => c.hasUpdate && c.latestVersion)
      if (updatable.length === 2) {
        toast.info(t('发现 Xray-core 与 mihomo 新版本'))
      } else if (updatable.length === 1) {
        toast.info(t('发现 {0} 新版本 {1}', updatable[0]!.displayName, updatable[0]!.latestVersion!))
      } else {
        toast.success(t('代理内核均为最新版本'))
      }
    }
  } catch (e) {
    const msg = message(e)
    errors.value = { xray: msg, mihomo: msg }
    if (!silent) toast.error(msg)
  } finally {
    checking.value = { xray: false, mihomo: false }
  }
}

async function checkOne(core: ProxyCoreState) {
  const key = coreKey(core)
  if (isCoreBusy(core)) return
  checking.value = { ...checking.value, [key]: true }
  errors.value = { ...errors.value, [key]: '' }
  try {
    const snap = await checkProxyCoreUpdates(key, includePrerelease.value)
    checked.value = { ...checked.value, [key]: true }
    const updated = key === 'xray' ? snap.xray : snap.mihomo
    if (updated.hasUpdate && updated.latestVersion) {
      toast.info(t('发现 {0} 新版本 {1}', updated.displayName, updated.latestVersion))
    } else {
      toast.success(t('{0} 已是最新版本', updated.displayName))
    }
  } catch (e) {
    const msg = message(e)
    errors.value = { ...errors.value, [key]: msg }
    toast.error(msg)
  } finally {
    checking.value = { ...checking.value, [key]: false }
  }
}

async function installVersion(core: ProxyCoreState, version: string) {
  const key = coreKey(core)
  if (isCoreBusy(core) || !version) return
  installing.value = { ...installing.value, [key]: version }
  errors.value = { ...errors.value, [key]: '' }
  try {
    await installProxyCoreVersion(key, version, true)
    toast.success(t('已安装并切换 {0} 至 {1}', core.displayName, version))
  } catch (e) {
    const msg = message(e)
    errors.value = { ...errors.value, [key]: msg }
    toast.error(msg)
  } finally {
    installing.value = { ...installing.value, [key]: '' }
  }
}

async function switchVersion(core: ProxyCoreState, targetVersion: string) {
  const key = coreKey(core)
  if (isCoreBusy(core)) return
  switching.value = { ...switching.value, [key]: true }
  errors.value = { ...errors.value, [key]: '' }
  try {
    await selectProxyCoreVersion(key, targetVersion)
    if (!targetVersion) {
      toast.success(t('已将 {0} 切回内置版本 ({1})', core.displayName, core.builtinVersion))
    } else {
      toast.success(t('已将 {0} 切换至 {1}', core.displayName, targetVersion))
    }
  } catch (e) {
    const msg = message(e)
    errors.value = { ...errors.value, [key]: msg }
    toast.error(msg)
  } finally {
    switching.value = { ...switching.value, [key]: false }
  }
}

function onPickVersion(core: ProxyCoreState, picked: string) {
  if (picked === currentValue(core)) return
  if (picked === 'builtin') {
    void switchVersion(core, '')
    return
  }
  if (picked.startsWith('use:')) {
    void switchVersion(core, picked.slice(4))
    return
  }
  if (picked.startsWith('install:')) {
    void installVersion(core, picked.slice(8))
  }
}

async function confirmDelete() {
  const target = deletingTarget.value
  if (!target || deletingBusy.value) return
  deletingBusy.value = true
  try {
    await deleteProxyCoreVersion(target.core, target.version)
    deletingTarget.value = undefined
    toast.success(t('已删除 {0} {1} 并切回内置版本', target.displayName, target.version))
  } catch (e) {
    toast.error(message(e))
  } finally {
    deletingBusy.value = false
  }
}

defineExpose({ checkAll })
</script>

<template>
  <section class="pref-section">
    <div class="section-head">
      <h2 class="section-title">{{ t('代理内核') }}</h2>
      <button
        type="button"
        class="head-action"
        :disabled="anyBusy || !coreList.length"
        @click="checkAll(false)"
      >
        <RefreshCw :size="12" :class="{ spin: checkingAny }" aria-hidden="true" />
        {{ checkingAny ? t('检查中…') : t('检查内核更新') }}
      </button>
    </div>

    <div class="pref-card">
      <div v-for="core in coreList" :key="core.core" class="row core-row">
        <div class="core-info">
          <div class="core-title-line">
            <h3 class="core-name">{{ core.displayName }}</h3>
            <span class="core-origin" :class="{ external: !core.usingBuiltin }">
              {{ core.usingBuiltin ? t('内置') : t('外部') }}
            </span>
          </div>
          <p class="core-status" :class="statusClass(core)" role="status">
            {{ statusText(core) }}
          </p>
        </div>

        <div class="core-controls">
          <AppSelect
            class="version-select"
            :model-value="currentValue(core)"
            :label="t('{0} 版本', core.displayName)"
            :items="versionOptions(core)"
            :disabled="isCoreBusy(core)"
            hide-label
            compact
            @update:model-value="(val) => onPickVersion(core, val)"
          />

          <button
            v-if="installing[coreKey(core)]"
            type="button"
            class="button compact-btn"
            disabled
          >
            <LoaderCircle :size="14" class="spin" aria-hidden="true" />
            {{ t('安装中…') }}
          </button>
          <AppTooltip
            v-else-if="core.hasUpdate && core.latestVersion"
            :text="t('下载并切换到 {0}', core.latestVersion)"
          >
            <button
              type="button"
              class="button primary compact-btn"
              :disabled="isCoreBusy(core)"
              @click="installVersion(core, core.latestVersion)"
            >
              <ArrowDownToLine :size="14" aria-hidden="true" />
              {{ t('更新') }}
            </button>
          </AppTooltip>
          <AppTooltip v-else :text="t('检查 {0} 更新', core.displayName)">
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('检查 {0} 更新', core.displayName)"
              :disabled="isCoreBusy(core)"
              @click="checkOne(core)"
            >
              <RefreshCw :size="14" :class="{ spin: checking[coreKey(core)] }" aria-hidden="true" />
            </button>
          </AppTooltip>

          <AppTooltip v-if="!core.usingBuiltin" :text="t('删除版本 {0}', core.activeVersion)">
            <button
              type="button"
              class="icon-btn danger"
              :aria-label="t('删除版本 {0}', core.activeVersion)"
              :disabled="isCoreBusy(core)"
              @click="
                deletingTarget = {
                  core: coreKey(core),
                  displayName: core.displayName,
                  version: core.activeVersion,
                }
              "
            >
              <Trash2 :size="14" aria-hidden="true" />
            </button>
          </AppTooltip>
        </div>
      </div>

      <div class="row">
        <div class="toggle-copy">
          <span class="toggle-label">{{ t('包含预发布版本') }}</span>
          <p class="toggle-hint">{{ t('检查内核更新时包含 Pre-Release 测试版，如遇兼容问题可随时切回内置版本') }}</p>
        </div>
        <AppSwitch v-model="includePrerelease" :aria-label="t('包含预发布版本')" />
      </div>
    </div>

    <ConfirmDialog
      :open="!!deletingTarget"
      :title="t('删除内核版本')"
      :description="
        deletingView
          ? t('删除已安装的 {0} {1}？删除后将自动切回内置版本。', deletingView.displayName, deletingView.version)
          : ''
      "
      :confirm-label="t('删除')"
      :busy="deletingBusy"
      @close="deletingTarget = undefined"
      @confirm="confirmDelete"
    />
  </section>
</template>

<style scoped>
.pref-section {
  display: grid;
  gap: 6px;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-inline: 14px 4px;
}
.section-title {
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.head-action {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 8px;
  border-radius: 6px;
  color: var(--label);
  font-size: 12px;
  font-weight: 500;
}
.head-action:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.head-action:disabled {
  opacity: 0.45;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 16px;
  min-height: 52px;
  padding: 10px 14px;
}
.core-row {
  flex-wrap: wrap;
}
.row + .row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.core-info {
  flex: 1 1 200px;
  min-width: 0;
  display: grid;
  gap: 3px;
}
.core-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
}
.core-name {
  margin: 0;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
  line-height: 1.3;
}
.core-origin {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1.4;
}
.core-origin.external {
  background: var(--accent-soft);
  color: var(--accent);
}
.core-status {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.4;
}
.core-status.has-update {
  color: var(--accent);
}
.core-status.has-error {
  color: var(--error);
}
.core-controls {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
}
.version-select {
  width: 164px;
  flex: none;
}
.version-select :deep(.select-trigger.compact) {
  height: 32px;
  border-radius: 7px;
  font-size: 12.5px;
}
.compact-btn {
  height: 32px;
  padding-inline: 11px;
  gap: 6px;
  font-size: 12.5px;
  flex-shrink: 0;
}
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 7px;
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  color: var(--label);
}
.icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.icon-btn.danger:enabled:hover {
  border-color: color-mix(in srgb, var(--error) 35%, transparent);
  background: var(--danger-soft);
  color: var(--error);
}
.icon-btn:disabled {
  opacity: 0.45;
}
.toggle-copy {
  flex: 1 1 200px;
  min-width: 0;
  display: grid;
  gap: 2px;
}
.toggle-label {
  font-size: 13.5px;
  color: var(--ink);
  line-height: 1.3;
}
.toggle-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.4;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
