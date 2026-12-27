<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Activity, ArrowDownUp, ChevronUp, Cpu, Gauge, HardDrive, MemoryStick, RefreshCw, X } from 'lucide-vue-next'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { Sessions, type ServerMetrics } from '../desktop'
import { message, rawMessage } from '../errors'
import { formatBytePair, formatRate, formatUptime, metricSeverity } from '../terminal/monitor'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ sessionId: string; active: boolean; local?: boolean; wsl?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const barEl = useTemplateRef('barEl')
const barWidth = shallowRef(900)
const metrics = shallowRef<ServerMetrics>()
const error = shallowRef('')
const manualRefreshing = shallowRef(false)

const detailsOpen = shallowRef(false)
const detailsPinned = shallowRef(false)
let hoverOpenTimer: number | undefined
let hoverCloseTimer: number | undefined

let timer: number | undefined
let disposed = false
let generation = 0
let sampleCount = 0

function clearHoverTimers() {
  window.clearTimeout(hoverOpenTimer)
  window.clearTimeout(hoverCloseTimer)
  hoverOpenTimer = undefined
  hoverCloseTimer = undefined
}

function onTriggerEnter() {
  window.clearTimeout(hoverCloseTimer)
  hoverCloseTimer = undefined
  if (!props.active || detailsOpen.value || !metrics.value) return
  hoverOpenTimer = window.setTimeout(() => {
    hoverOpenTimer = undefined
    if (!disposed && props.active && metrics.value) detailsOpen.value = true
  }, 160)
}

function onHoverLeave() {
  window.clearTimeout(hoverOpenTimer)
  hoverOpenTimer = undefined
  if (detailsPinned.value) return
  hoverCloseTimer = window.setTimeout(() => {
    hoverCloseTimer = undefined
    if (!detailsPinned.value) detailsOpen.value = false
  }, 160)
}

function onPopoverEnter() {
  window.clearTimeout(hoverCloseTimer)
  hoverCloseTimer = undefined
}

function onTriggerClick() {
  clearHoverTimers()
  if (detailsOpen.value && detailsPinned.value) {
    detailsPinned.value = false
    detailsOpen.value = false
  } else {
    detailsPinned.value = true
    detailsOpen.value = true
  }
}

function onOpenChange(next: boolean) {
  detailsOpen.value = next
  if (!next) detailsPinned.value = false
}

function stopPolling() {
  window.clearTimeout(timer)
  timer = undefined
}

async function poll(manual = false) {
  if (disposed || !props.active || !props.sessionId) return
  stopPolling()
  const run = ++generation
  const sid = props.sessionId
  if (manual) {
    manualRefreshing.value = true
    error.value = ''
  }
  try {
    const data = await Sessions.Metrics(sid)
    if (disposed || run !== generation || sid !== props.sessionId) return
    metrics.value = data
    error.value = ''
    sampleCount++
    // Warm up CPU and network deltas quickly on the second sample, then poll every 3s.
    const nextDelay = sampleCount === 1 && (data.cpuPercent < 0 || data.netRxPerSec < 0) ? 1000 : 3000
    if (props.active) timer = window.setTimeout(() => void poll(), nextDelay)
  } catch (e) {
    if (disposed || run !== generation || sid !== props.sessionId) return
    error.value = rawMessage(e)
    // Stop polling automatically on unsupported hosts or closed sessions.
    if (!/不支持|已关闭/.test(error.value) && props.active) {
      timer = window.setTimeout(() => void poll(), 5000)
    }
  } finally {
    if (run === generation) manualRefreshing.value = false
  }
}

let observer: ResizeObserver | undefined
onMounted(() => {
  if (!barEl.value) return
  barWidth.value = barEl.value.clientWidth || 900
  observer = new ResizeObserver(() => {
    if (barEl.value?.clientWidth) barWidth.value = barEl.value.clientWidth
  })
  observer.observe(barEl.value)
})

watch(
  [() => props.sessionId, () => props.active],
  ([sid, active], [prevSid]) => {
    if (sid !== prevSid) {
      metrics.value = undefined
      error.value = ''
      sampleCount = 0
      clearHoverTimers()
      detailsOpen.value = false
      detailsPinned.value = false
    }
    if (!active) {
      clearHoverTimers()
      detailsOpen.value = false
      detailsPinned.value = false
    }
    stopPolling()
    generation++
    if (sid && active) void poll()
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  disposed = true
  generation++
  stopPolling()
  clearHoverTimers()
  observer?.disconnect()
})

const cpuText = computed(() => {
  const v = metrics.value?.cpuPercent
  return v === undefined || v < 0 ? '—' : `${Math.round(v)}%`
})
const cpuPct = computed(() => Math.max(0, Math.min(100, metrics.value?.cpuPercent ?? 0)))
const memPct = computed(() => Math.max(0, Math.min(100, metrics.value?.memPercent ?? 0)))
const diskPct = computed(() => Math.max(0, Math.min(100, metrics.value?.diskPercent ?? 0)))
const uptimeText = computed(() => formatUptime(metrics.value?.uptimeSeconds ?? 0))
const hasLoad = computed(() => (metrics.value?.load1 ?? -1) >= 0)
const diskLabelText = computed(() =>
  metrics.value?.diskLabel ? t('磁盘 {0}', metrics.value.diskLabel) : t('根分区 /'),
)
const monitorTitle = computed(() =>
  props.local ? (props.wsl ? t('WSL 资源') : t('本机资源')) : t('服务器资源'),
)

const showMeters = computed(() => barWidth.value >= 380)
const showDisk = computed(() => barWidth.value >= 340)
const showNet = computed(() => barWidth.value >= 500)
const showLoad = computed(() => barWidth.value >= 670)

const hiddenCount = computed(() => {
  const m = metrics.value
  if (!m) return 0
  let hidden = 0
  if (m.diskTotal > 0 && !showDisk.value) hidden++
  if (m.netRxPerSec >= 0 && !showNet.value) hidden++
  if (hasLoad.value && !showLoad.value) hidden++
  return hidden
})
</script>

<template>
  <div ref="barEl" class="monitor-bar" role="status" :aria-label="t('资源监控栏')">
    <template v-if="error && !metrics">
      <Activity :size="13" class="m-icon warn" aria-hidden="true" />
      <span class="m-error truncate">{{ message(error) }}</span>
    </template>
    <template v-else-if="metrics">
      <AppTooltip :text="t('CPU 使用率：{0}', cpuText)" side="top">
        <span class="metric" :data-level="metrics.cpuPercent >= 0 ? metricSeverity(metrics.cpuPercent) : 'normal'">
          <Cpu :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ cpuText }}</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: cpuPct + '%', minWidth: cpuPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.memTotal > 0"
        :text="t('内存：{0} ({1}%)', formatBytePair(metrics.memUsed, metrics.memTotal), metrics.memPercent.toFixed(1))"
        side="top"
      >
        <span class="metric" :data-level="metricSeverity(metrics.memPercent)">
          <MemoryStick :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ formatBytePair(metrics.memUsed, metrics.memTotal) }}</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: memPct + '%', minWidth: memPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.diskTotal > 0 && showDisk"
        :text="t('{0}：{1} ({2}%)', diskLabelText, formatBytePair(metrics.diskUsed, metrics.diskTotal), metrics.diskPercent.toFixed(1))"
        side="top"
      >
        <span class="metric" :data-level="metricSeverity(metrics.diskPercent)">
          <HardDrive :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ Math.round(metrics.diskPercent) }}%</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: diskPct + '%', minWidth: diskPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.netRxPerSec >= 0 && showNet"
        :text="t('网络：下行 {0} · 上行 {1}', formatRate(metrics.netRxPerSec), formatRate(metrics.netTxPerSec))"
        side="top"
      >
        <span class="metric net">
          <ArrowDownUp :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">↓{{ formatRate(metrics.netRxPerSec) }} ↑{{ formatRate(metrics.netTxPerSec) }}</span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="hasLoad && showLoad"
        :text="
          uptimeText
            ? t('平均负载：{0} / {1} / {2} · 运行 {3}', metrics.load1.toFixed(2), metrics.load5.toFixed(2), metrics.load15.toFixed(2), uptimeText)
            : t('平均负载：{0} / {1} / {2}', metrics.load1.toFixed(2), metrics.load5.toFixed(2), metrics.load15.toFixed(2))
        "
        side="top"
      >
        <span class="metric load">
          <Gauge :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">
            {{ metrics.load1.toFixed(2) }}<span class="m-sep">/</span>{{ metrics.load5.toFixed(2) }}<span class="m-sep">/</span>{{ metrics.load15.toFixed(2) }}
          </span>
        </span>
      </AppTooltip>
    </template>
    <template v-else>
      <Activity :size="13" class="m-icon" aria-hidden="true" />
      <span class="m-muted">{{ local ? t('正在采集本机资源…') : t('正在采集服务器资源…') }}</span>
    </template>

    <div class="m-actions">
      <PopoverRoot v-if="metrics" :open="detailsOpen" @update:open="onOpenChange">
        <PopoverTrigger as-child>
          <button
            type="button"
            class="m-btn m-details-trigger"
            :class="{ open: detailsOpen, overflow: hiddenCount > 0 }"
            :aria-label="t('查看资源详情')"
            @mouseenter="onTriggerEnter"
            @mouseleave="onHoverLeave"
            @click.prevent="onTriggerClick"
          >
            <span v-if="hiddenCount > 0" class="m-more-count">+{{ hiddenCount }}</span>
            <ChevronUp :size="12" class="m-chevron" aria-hidden="true" />
          </button>
        </PopoverTrigger>
        <PopoverPortal>
          <PopoverContent
            class="monitor-popover popup popup-surface"
            side="top"
            align="end"
            :side-offset="8"
            :collision-padding="12"
            @open-auto-focus.prevent
            @close-auto-focus.prevent
            @mouseenter="onPopoverEnter"
            @mouseleave="onHoverLeave"
          >
            <div class="pop-body">
              <div class="pop-head">
                <span class="pop-title">{{ monitorTitle }}</span>
                <span v-if="uptimeText" class="pop-uptime">{{ t('运行 {0}', uptimeText) }}</span>
              </div>
              <div class="pop-card">
                <div class="pop-row stacked" :data-level="metrics.cpuPercent >= 0 ? metricSeverity(metrics.cpuPercent) : 'normal'">
                  <div class="pop-line">
                    <span class="pop-label"><Cpu :size="13" aria-hidden="true" />CPU</span>
                    <span class="pop-val">{{ cpuText }}</span>
                  </div>
                  <span class="pop-meter" aria-hidden="true">
                    <span class="fill" :style="{ width: cpuPct + '%', minWidth: cpuPct > 0 ? '4px' : '0' }" />
                  </span>
                </div>
                <div v-if="metrics.memTotal > 0" class="pop-row stacked" :data-level="metricSeverity(metrics.memPercent)">
                  <div class="pop-line">
                    <span class="pop-label"><MemoryStick :size="13" aria-hidden="true" />{{ t('内存') }}</span>
                    <span class="pop-right">
                      <span class="pop-val">{{ formatBytePair(metrics.memUsed, metrics.memTotal) }}</span>
                      <span class="pop-sub">{{ Math.round(metrics.memPercent) }}%</span>
                    </span>
                  </div>
                  <span class="pop-meter" aria-hidden="true">
                    <span class="fill" :style="{ width: memPct + '%', minWidth: memPct > 0 ? '4px' : '0' }" />
                  </span>
                </div>
                <div v-if="metrics.diskTotal > 0" class="pop-row stacked" :data-level="metricSeverity(metrics.diskPercent)">
                  <div class="pop-line">
                    <span class="pop-label"><HardDrive :size="13" aria-hidden="true" />{{ diskLabelText }}</span>
                    <span class="pop-right">
                      <span class="pop-val">{{ formatBytePair(metrics.diskUsed, metrics.diskTotal) }}</span>
                      <span class="pop-sub">{{ Math.round(metrics.diskPercent) }}%</span>
                    </span>
                  </div>
                  <span class="pop-meter" aria-hidden="true">
                    <span class="fill" :style="{ width: diskPct + '%', minWidth: diskPct > 0 ? '4px' : '0' }" />
                  </span>
                </div>
                <div v-if="metrics.netRxPerSec >= 0" class="pop-row">
                  <span class="pop-label"><ArrowDownUp :size="13" aria-hidden="true" />{{ t('网络') }}</span>
                  <span class="pop-net">
                    <span class="pop-val">↓{{ formatRate(metrics.netRxPerSec) }}</span>
                    <span class="pop-val">↑{{ formatRate(metrics.netTxPerSec) }}</span>
                  </span>
                </div>
                <div v-if="hasLoad" class="pop-row">
                  <span class="pop-label"><Gauge :size="13" aria-hidden="true" />{{ t('平均负载') }}</span>
                  <span class="pop-val">
                    {{ metrics.load1.toFixed(2) }}<span class="m-sep">/</span>{{ metrics.load5.toFixed(2) }}<span class="m-sep">/</span>{{ metrics.load15.toFixed(2) }}
                  </span>
                </div>
              </div>
            </div>
          </PopoverContent>
        </PopoverPortal>
      </PopoverRoot>

      <button
        type="button"
        class="m-btn"
        :aria-label="t('刷新资源数据')"
        :disabled="manualRefreshing || !sessionId"
        @click="poll(true)"
      >
        <RefreshCw :size="12" :class="{ spin: manualRefreshing }" aria-hidden="true" />
      </button>
      <button type="button" class="m-btn" :aria-label="t('隐藏资源监控栏')" @click="emit('close')">
        <X :size="12" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.monitor-bar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 14px;
  height: 28px;
  padding: 0 10px 0 16px;
  border-top: 1px solid var(--separator);
  background: color-mix(in srgb, var(--panel) 84%, transparent);
  color: var(--label);
  font: 11.5px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
}
.metric {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.m-icon {
  color: var(--muted);
  flex-shrink: 0;
}
.m-icon.warn {
  color: var(--broadcast);
}
.m-val {
  color: var(--ink);
}
.m-sep {
  color: var(--muted);
  margin-inline: 2px;
}
.m-muted,
.m-error {
  font-family: var(--font);
  font-size: 12px;
  color: var(--muted);
}
.m-error {
  color: var(--label);
}
.meter {
  width: 28px;
  height: 4px;
  border-radius: 999px;
  background: var(--hover);
  overflow: hidden;
  flex-shrink: 0;
}
.pop-meter {
  display: block;
  width: 100%;
  height: 4px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--ink) 8%, transparent);
  overflow: hidden;
}
.fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
}
.metric[data-level='warn'] .fill,
.pop-row[data-level='warn'] .fill {
  background: var(--broadcast);
}
.metric[data-level='high'] .fill,
.pop-row[data-level='high'] .fill {
  background: var(--error);
}
.metric[data-level='high'] .m-val,
.pop-row[data-level='high'] .pop-val {
  color: var(--error);
}
.m-actions {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}
.m-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 5px;
  color: var(--muted);
}
.m-btn:hover:not(:disabled) {
  background: var(--hover);
  color: var(--ink);
}
.m-btn:disabled {
  opacity: 0.45;
}
.m-details-trigger.overflow {
  width: auto;
  gap: 2px;
  padding: 0 6px;
  background: var(--group-surface);
  color: var(--label);
}
.m-details-trigger.open {
  background: var(--accent-soft);
  color: var(--accent);
}
.m-details-trigger.open .m-chevron {
  rotate: 180deg;
}
.m-more-count {
  font: 550 11px/1 var(--mono);
}
:global(.monitor-popover) {
  z-index: 60;
  outline: none;
  transform-origin: var(--reka-popover-content-transform-origin);
  --popup-scale: 0.96;
}
.pop-body {
  width: 272px;
  padding: 12px 14px 4px;
  display: grid;
}
.pop-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-bottom: 9px;
  border-bottom: 1px solid var(--group-divider);
}
.pop-title {
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 560;
}
.pop-uptime {
  color: var(--muted);
  font: 11.5px/1 var(--mono);
  font-variant-numeric: tabular-nums;
}
.pop-card {
  display: grid;
}
.pop-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 34px;
  padding: 8px 0;
}
.pop-row.stacked {
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding-block: 9px;
}
.pop-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.pop-row + .pop-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.pop-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--label);
  font-size: 12px;
  white-space: nowrap;
}
.pop-label svg {
  color: var(--muted);
  flex-shrink: 0;
}
.pop-right {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.pop-net {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.pop-val {
  color: var(--ink);
  font: 11.5px/1.2 var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.pop-sub {
  color: var(--muted);
  font: 11px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  min-width: 28px;
  text-align: right;
}
@media (prefers-reduced-motion: no-preference) {
  .fill {
    transition: width 220ms var(--ease);
  }
  .m-chevron {
    transition: rotate 150ms var(--ease);
  }
  .spin {
    animation: monitor-spin 0.8s linear infinite;
  }
  @keyframes monitor-spin {
    to {
      rotate: 360deg;
    }
  }
}
</style>
