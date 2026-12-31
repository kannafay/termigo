<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Activity, ArrowDownUp, ChevronUp, Cpu, Gauge, HardDrive, MemoryStick, RefreshCw, X } from 'lucide-vue-next'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { Sessions, type DiskMetric, type NetMetric, type ServerMetrics } from '../desktop'
import { message, rawMessage } from '../errors'
import { formatBytePair, formatCompactBytes, formatRate, formatUptime, metricSeverity } from '../terminal/monitor'
import { sidebarFolding } from '../composables/sidebarMotion'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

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
let activeRun = 0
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
  if (activeRun === generation && activeRun > 0) {
    if (manual) {
      manualRefreshing.value = true
      error.value = ''
    }
    return
  }
  stopPolling()
  const run = ++generation
  activeRun = run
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
    if (activeRun === run) activeRun = 0
    if (run === generation) manualRefreshing.value = false
  }
}

let observer: ResizeObserver | undefined
let needsMeasure = false

function measureBar() {
  const w = barEl.value?.clientWidth
  if (w) barWidth.value = w
  needsMeasure = false
}

onMounted(() => {
  if (!barEl.value) return
  if (props.active && !sidebarFolding.value) measureBar()
  else needsMeasure = true
  observer = new ResizeObserver(() => {
    if (!props.active || sidebarFolding.value) {
      needsMeasure = true
      return
    }
    measureBar()
  })
  observer.observe(barEl.value)
})

watch(
  [() => props.active, sidebarFolding],
  ([active, folding]) => {
    if (!active) {
      needsMeasure = true
      return
    }
    if (!folding && needsMeasure) measureBar()
  },
  { flush: 'post' },
)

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
    activeRun = 0
    manualRefreshing.value = false
    if (sid && active) void poll()
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  disposed = true
  generation++
  activeRun = 0
  manualRefreshing.value = false
  stopPolling()
  clearHoverTimers()
  observer?.disconnect()
})

function clampPct(v: number | undefined): number {
  if (v === undefined || !Number.isFinite(v)) return 0
  return Math.max(0, Math.min(100, v))
}

function diskTag(d: DiskMetric): string {
  return d.label || d.filesystem || ''
}

function diskTitle(d: DiskMetric): string {
  return d.label ? `${d.mount} ${d.label}` : d.mount
}

const cpuText = computed(() => {
  const v = metrics.value?.cpuPercent
  return v === undefined || v < 0 ? '—' : `${Math.round(v)}%`
})
const cpuPct = computed(() => clampPct(metrics.value?.cpuPercent))
const memPct = computed(() => clampPct(metrics.value?.memPercent))
const diskPct = computed(() => clampPct(metrics.value?.diskPercent))
const uptimeText = computed(() => formatUptime(metrics.value?.uptimeSeconds ?? 0))
const hasLoad = computed(() => (metrics.value?.load1 ?? -1) >= 0)
const diskLabelText = computed(() =>
  metrics.value?.diskLabel ? t('磁盘 {0}', metrics.value.diskLabel) : t('根分区 /'),
)
const monitorTitle = computed(() =>
  props.local ? (props.wsl ? t('WSL 资源') : t('本机资源')) : t('服务器资源'),
)

const procsText = computed(() => {
  const m = metrics.value
  if (!m?.procsTotal) return ''
  if (m.procsRunning && m.procsRunning > 0) return t('{0}/{1} 任务', m.procsRunning, m.procsTotal)
  return t('{0} 进程', m.procsTotal)
})

const cpuBreakdown = computed<string[]>(() => {
  const m = metrics.value
  if (!m || m.cpuUserPercent < 0 || m.cpuSysPercent < 0) return []
  const parts = [
    t('用户 {0}%', m.cpuUserPercent.toFixed(1)),
    t('系统 {0}%', m.cpuSysPercent.toFixed(1)),
  ]
  if (m.cpuIOWaitPercent > 0) parts.push(`I/O ${m.cpuIOWaitPercent.toFixed(1)}%`)
  return parts
})

const cpuTooltip = computed(() => {
  const m = metrics.value
  const head = m?.cpuCores
    ? `${t('CPU 使用率：{0}', cpuText.value)} · ${t('{0} 核', m.cpuCores)}`
    : t('CPU 使用率：{0}', cpuText.value)
  return cpuBreakdown.value.length ? `${head}\n${cpuBreakdown.value.join(' · ')}` : head
})

const memMetaParts = computed<string[]>(() => {
  const m = metrics.value
  if (!m) return []
  const parts: string[] = []
  if (m.memAvail && m.memAvail > 0) parts.push(t('可用 {0}', formatCompactBytes(m.memAvail)))
  if (m.memCached && m.memCached > 0) parts.push(t('缓存 {0}', formatCompactBytes(m.memCached)))
  return parts
})

const hasSwap = computed(() => (metrics.value?.swapTotal ?? 0) > 0)
const swapPct = computed(() => clampPct(metrics.value?.swapPercent))
const swapLabel = computed(() => (metrics.value?.swapKind === 'commit' ? t('虚拟内存') : t('交换内存')))

const memTooltip = computed(() => {
  const m = metrics.value
  if (!m || m.memTotal <= 0) return ''
  const lines = [t('内存：{0} ({1}%)', formatBytePair(m.memUsed, m.memTotal), m.memPercent.toFixed(1))]
  if (hasSwap.value && m.swapTotal) {
    lines.push(t('{0}：{1} ({2}%)', swapLabel.value, formatBytePair(m.swapUsed ?? 0, m.swapTotal), (m.swapPercent ?? 0).toFixed(1)))
  }
  return lines.join('\n')
})

const disksList = computed<DiskMetric[]>(() => {
  const m = metrics.value
  if (!m) return []
  if (m.disks && m.disks.length > 0) return m.disks
  if (m.diskTotal > 0) {
    return [{
      mount: m.diskLabel || '/',
      used: m.diskUsed,
      total: m.diskTotal,
      percent: m.diskPercent,
    }]
  }
  return []
})

const singleDisk = computed(() => (disksList.value.length === 1 ? disksList.value[0] : undefined))

const diskTooltip = computed(() => {
  const list = disksList.value
  if (!list.length) return ''
  if (list.length === 1) {
    const d = list[0]!
    const name = d.label ? diskTitle(d) : diskLabelText.value
    return t('{0}：{1} ({2}%)', name, formatBytePair(d.used, d.total), d.percent.toFixed(1))
  }
  return list
    .map((d) => t('{0}：{1} ({2}%)', diskTitle(d), formatBytePair(d.used, d.total), d.percent.toFixed(1)))
    .join('\n')
})

const hasNetTotals = computed(() => {
  const m = metrics.value
  return Boolean(m && ((m.netRxTotal ?? 0) > 0 || (m.netTxTotal ?? 0) > 0))
})

const netInterfaces = computed<NetMetric[]>(() => {
  const list = metrics.value?.netInterfaces
  if (!list?.length) return []
  const active = list.filter(
    (item) => item.rxPerSec > 0 || item.txPerSec > 0 || (item.rxTotal ?? 0) > 0 || (item.txTotal ?? 0) > 0,
  )
  return (active.length ? active : list).slice(0, 4)
})

const singleNetInterface = computed(() =>
  netInterfaces.value.length === 1 ? netInterfaces.value[0] : undefined,
)

const netStacked = computed(() => hasNetTotals.value || netInterfaces.value.length > 1)

const netTooltip = computed(() => {
  const m = metrics.value
  if (!m || m.netRxPerSec < 0) return ''
  const head = t('网络：下行 {0} · 上行 {1}', formatRate(m.netRxPerSec), formatRate(m.netTxPerSec))
  if (!hasNetTotals.value) return head
  return `${head}\n${t('累计：下行 {0} · 上行 {1}', formatCompactBytes(m.netRxTotal ?? 0), formatCompactBytes(m.netTxTotal ?? 0))}`
})

const showMeters = computed(() => barWidth.value >= 380)
const showDisk = computed(() => barWidth.value >= 340)
const showNet = computed(() => barWidth.value >= 500)
const showLoad = computed(() => barWidth.value >= 670)

const hiddenCount = computed(() => {
  const m = metrics.value
  if (!m) return 0
  let hidden = 0
  if (disksList.value.length > 0 && !showDisk.value) hidden++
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
      <AppTooltip :text="cpuTooltip" side="top">
        <span class="metric" :data-level="metrics.cpuPercent >= 0 ? metricSeverity(metrics.cpuPercent) : 'normal'">
          <Cpu :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ cpuText }}</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: cpuPct + '%', minWidth: cpuPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip v-if="metrics.memTotal > 0" :text="memTooltip" side="top">
        <span class="metric" :data-level="metricSeverity(metrics.memPercent)">
          <MemoryStick :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ formatBytePair(metrics.memUsed, metrics.memTotal) }}</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: memPct + '%', minWidth: memPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip v-if="disksList.length > 0 && showDisk" :text="diskTooltip" side="top">
        <span class="metric" :data-level="metricSeverity(metrics.diskPercent)">
          <HardDrive :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ Math.round(metrics.diskPercent) }}%</span>
          <span v-if="showMeters" class="meter" aria-hidden="true"><span class="fill" :style="{ width: diskPct + '%', minWidth: diskPct > 0 ? '3px' : '0' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip v-if="metrics.netRxPerSec >= 0 && showNet" :text="netTooltip" side="top">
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
                <span v-if="procsText || uptimeText" class="pop-head-meta">
                  <span v-if="procsText">{{ procsText }}</span>
                  <span v-if="procsText && uptimeText" class="pop-dot" aria-hidden="true">·</span>
                  <span v-if="uptimeText">{{ t('运行 {0}', uptimeText) }}</span>
                </span>
              </div>
              <div class="pop-card">
                <div class="pop-row stacked" :data-level="metrics.cpuPercent >= 0 ? metricSeverity(metrics.cpuPercent) : 'normal'">
                  <div class="pop-line">
                    <span class="pop-label">
                      <Cpu :size="13" aria-hidden="true" />
                      <span>CPU</span>
                      <span v-if="metrics.cpuCores" class="pop-tag">{{ t('{0} 核', metrics.cpuCores) }}</span>
                    </span>
                    <span class="pop-val">{{ cpuText }}</span>
                  </div>
                  <span class="pop-meter" aria-hidden="true">
                    <span class="fill" :style="{ width: cpuPct + '%', minWidth: cpuPct > 0 ? '4px' : '0' }" />
                  </span>
                  <div v-if="cpuBreakdown.length" class="pop-meta-line">
                    <span v-for="part in cpuBreakdown" :key="part">{{ part }}</span>
                  </div>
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
                  <div v-if="memMetaParts.length" class="pop-meta-line">
                    <span v-for="part in memMetaParts" :key="part">{{ part }}</span>
                  </div>
                  <div v-if="hasSwap && metrics.swapTotal" class="pop-subrow" :data-level="metricSeverity(swapPct)">
                    <div class="pop-line">
                      <span class="pop-sub-label">{{ swapLabel }}</span>
                      <span class="pop-right">
                        <span class="pop-val dim">{{ formatBytePair(metrics.swapUsed ?? 0, metrics.swapTotal) }}</span>
                        <span class="pop-sub">{{ Math.round(swapPct) }}%</span>
                      </span>
                    </div>
                    <span class="pop-meter slim" aria-hidden="true">
                      <span class="fill" :style="{ width: swapPct + '%', minWidth: swapPct > 0 ? '3px' : '0' }" />
                    </span>
                  </div>
                </div>

                <div v-if="singleDisk" class="pop-row stacked" :data-level="metricSeverity(singleDisk.percent)">
                  <div class="pop-line">
                    <span class="pop-label min-w-0">
                      <HardDrive :size="13" aria-hidden="true" />
                      <span class="truncate">{{ diskLabelText }}</span>
                      <span v-if="diskTag(singleDisk)" class="pop-tag truncate">{{ diskTag(singleDisk) }}</span>
                    </span>
                    <span class="pop-right">
                      <span class="pop-val">{{ formatBytePair(singleDisk.used, singleDisk.total) }}</span>
                      <span class="pop-sub">{{ Math.round(singleDisk.percent) }}%</span>
                    </span>
                  </div>
                  <span class="pop-meter" aria-hidden="true">
                    <span class="fill" :style="{ width: clampPct(singleDisk.percent) + '%', minWidth: singleDisk.percent > 0 ? '4px' : '0' }" />
                  </span>
                </div>

                <div v-else-if="disksList.length > 1" class="pop-row stacked pop-disks">
                  <div class="pop-line">
                    <span class="pop-label">
                      <HardDrive :size="13" aria-hidden="true" />
                      <span>{{ t('磁盘') }}</span>
                      <span class="pop-tag">{{ disksList.length }}</span>
                    </span>
                  </div>
                  <ScrollArea v-if="disksList.length > 4" class="pop-disk-scroll" fade padding="0 8px 0 0">
                    <div class="pop-disk-list">
                      <div
                        v-for="disk in disksList"
                        :key="disk.mount"
                        class="pop-disk-item"
                        :data-level="metricSeverity(disk.percent)"
                      >
                        <div class="pop-line">
                          <AppTooltip :text="diskTitle(disk)" side="top" when-truncated>
                            <span class="pop-disk-name">
                              <span class="pop-disk-mount truncate">{{ disk.mount }}</span>
                              <span v-if="diskTag(disk)" class="pop-tag truncate">{{ diskTag(disk) }}</span>
                            </span>
                          </AppTooltip>
                          <span class="pop-right">
                            <span class="pop-val">{{ formatBytePair(disk.used, disk.total) }}</span>
                            <span class="pop-sub">{{ Math.round(disk.percent) }}%</span>
                          </span>
                        </div>
                        <span class="pop-meter slim" aria-hidden="true">
                          <span class="fill" :style="{ width: clampPct(disk.percent) + '%', minWidth: disk.percent > 0 ? '3px' : '0' }" />
                        </span>
                      </div>
                    </div>
                  </ScrollArea>
                  <div v-else class="pop-disk-list">
                    <div
                      v-for="disk in disksList"
                      :key="disk.mount"
                      class="pop-disk-item"
                      :data-level="metricSeverity(disk.percent)"
                    >
                      <div class="pop-line">
                        <AppTooltip :text="diskTitle(disk)" side="top" when-truncated>
                          <span class="pop-disk-name">
                            <span class="pop-disk-mount truncate">{{ disk.mount }}</span>
                            <span v-if="diskTag(disk)" class="pop-tag truncate">{{ diskTag(disk) }}</span>
                          </span>
                        </AppTooltip>
                        <span class="pop-right">
                          <span class="pop-val">{{ formatBytePair(disk.used, disk.total) }}</span>
                          <span class="pop-sub">{{ Math.round(disk.percent) }}%</span>
                        </span>
                      </div>
                      <span class="pop-meter slim" aria-hidden="true">
                        <span class="fill" :style="{ width: clampPct(disk.percent) + '%', minWidth: disk.percent > 0 ? '3px' : '0' }" />
                      </span>
                    </div>
                  </div>
                </div>

                <div v-if="metrics.netRxPerSec >= 0" class="pop-row" :class="{ stacked: netStacked }">
                  <div class="pop-line">
                    <span class="pop-label min-w-0">
                      <ArrowDownUp :size="13" aria-hidden="true" />
                      <span>{{ t('网络') }}</span>
                      <AppTooltip v-if="singleNetInterface" :text="singleNetInterface.name" side="top" when-truncated>
                        <span class="pop-tag pop-net-tag truncate">{{ singleNetInterface.name }}</span>
                      </AppTooltip>
                    </span>
                    <span class="pop-net">
                      <span class="pop-val">↓{{ formatRate(metrics.netRxPerSec) }}</span>
                      <span class="pop-val">↑{{ formatRate(metrics.netTxPerSec) }}</span>
                    </span>
                  </div>
                  <div v-if="hasNetTotals" class="pop-meta-line split">
                    <span>{{ t('累计') }}</span>
                    <span class="pop-net">
                      <span>↓{{ formatCompactBytes(metrics.netRxTotal ?? 0) }}</span>
                      <span>↑{{ formatCompactBytes(metrics.netTxTotal ?? 0) }}</span>
                    </span>
                  </div>
                  <div v-if="netInterfaces.length > 1" class="pop-ifaces">
                    <div v-for="iface in netInterfaces" :key="iface.name" class="pop-iface-row">
                      <AppTooltip :text="iface.name" side="top" when-truncated>
                        <span class="pop-iface-name truncate">{{ iface.name }}</span>
                      </AppTooltip>
                      <span class="pop-net">
                        <span class="pop-iface-val">↓{{ formatRate(iface.rxPerSec) }}</span>
                        <span class="pop-iface-val">↑{{ formatRate(iface.txPerSec) }}</span>
                      </span>
                    </div>
                  </div>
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
.pop-meter.slim {
  height: 3px;
}
.fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
}
.metric[data-level='warn'] .fill,
.pop-row[data-level='warn'] > .pop-meter .fill,
.pop-subrow[data-level='warn'] .fill,
.pop-disk-item[data-level='warn'] .fill {
  background: var(--broadcast);
}
.metric[data-level='high'] .fill,
.pop-row[data-level='high'] > .pop-meter .fill,
.pop-subrow[data-level='high'] .fill,
.pop-disk-item[data-level='high'] .fill {
  background: var(--error);
}
.metric[data-level='high'] .m-val,
.pop-row[data-level='high'] > .pop-line .pop-val,
.pop-subrow[data-level='high'] .pop-val,
.pop-disk-item[data-level='high'] .pop-val {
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
.m-btn:not(.open):hover:not(:disabled) {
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
  width: 316px;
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
  white-space: nowrap;
}
.pop-head-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  color: var(--muted);
  font: 11px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.pop-dot {
  opacity: 0.6;
}
.pop-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.pop-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 34px;
  padding: 8px 0;
  min-width: 0;
}
.pop-row.stacked {
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding-block: 9px;
}
.pop-line {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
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
.pop-tag {
  color: var(--muted);
  font: 10.5px/1.2 var(--mono);
  background: var(--group-surface);
  border-radius: 4px;
  padding: 1px 5px;
  max-width: 96px;
  flex-shrink: 0;
}
.pop-net-tag {
  max-width: 108px;
  flex-shrink: 1;
}
.pop-meta-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 10px;
  color: var(--muted);
  font: 11px/1.25 var(--mono);
  font-variant-numeric: tabular-nums;
}
.pop-meta-line.split {
  justify-content: space-between;
  flex-wrap: nowrap;
}
.pop-subrow {
  display: grid;
  gap: 4px;
  margin-top: 2px;
}
.pop-sub-label {
  color: var(--muted);
  font-size: 11px;
  white-space: nowrap;
}
.pop-disk-scroll {
  max-height: 176px;
}
.pop-disk-list {
  display: grid;
  gap: 8px;
  padding-top: 2px;
}
.pop-disk-item {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.pop-disk-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1 1 auto;
}
.pop-disk-mount {
  color: var(--ink);
  font: 11.5px/1.2 var(--mono);
}
.pop-ifaces {
  display: grid;
  gap: 5px;
  padding-top: 2px;
}
.pop-iface-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
}
.pop-iface-name {
  color: var(--muted);
  font-size: 11px;
  min-width: 0;
  flex: 1 1 auto;
}
.pop-iface-val {
  color: var(--label);
  font: 11px/1.2 var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.pop-right {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-shrink: 0;
}
.pop-net {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex-shrink: 0;
}
.pop-val {
  color: var(--ink);
  font: 11.5px/1.2 var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.pop-val.dim {
  color: var(--label);
  font-size: 11px;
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
