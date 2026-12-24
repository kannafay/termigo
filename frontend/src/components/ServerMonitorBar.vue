<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { Activity, ArrowDownUp, Cpu, Gauge, HardDrive, MemoryStick, RefreshCw, X } from 'lucide-vue-next'
import { Sessions, type ServerMetrics } from '../desktop'
import { message, rawMessage } from '../errors'
import { formatBytePair, formatRate, formatUptime, metricSeverity } from '../terminal/monitor'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ sessionId: string; active: boolean }>()
const emit = defineEmits<{ close: [] }>()

const metrics = shallowRef<ServerMetrics>()
const error = shallowRef('')
const loading = shallowRef(false)
let timer: number | undefined
let disposed = false
let generation = 0
let sampleCount = 0

function stopPolling() {
  window.clearTimeout(timer)
  timer = undefined
}

async function poll(manual = false) {
  if (disposed || !props.active || !props.sessionId) return
  stopPolling()
  const run = ++generation
  const sid = props.sessionId
  loading.value = true
  if (manual) error.value = ''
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
    if (run === generation) loading.value = false
  }
}

watch(
  [() => props.sessionId, () => props.active],
  ([sid, active], [prevSid]) => {
    if (sid !== prevSid) {
      metrics.value = undefined
      error.value = ''
      sampleCount = 0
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
})

const cpuText = computed(() => {
  const v = metrics.value?.cpuPercent
  return v === undefined || v < 0 ? '—' : `${Math.round(v)}%`
})
const cpuPct = computed(() => Math.max(0, Math.min(100, metrics.value?.cpuPercent ?? 0)))
const memPct = computed(() => Math.max(0, Math.min(100, metrics.value?.memPercent ?? 0)))
const diskPct = computed(() => Math.max(0, Math.min(100, metrics.value?.diskPercent ?? 0)))
const uptimeText = computed(() => formatUptime(metrics.value?.uptimeSeconds ?? 0))
</script>

<template>
  <div class="monitor-bar" role="status" :aria-label="t('资源监控栏')">
    <template v-if="error && !metrics">
      <Activity :size="13" class="m-icon warn" aria-hidden="true" />
      <span class="m-error truncate">{{ message(error) }}</span>
    </template>
    <template v-else-if="metrics">
      <AppTooltip :text="t('CPU 使用率：{0}', cpuText)" side="top">
        <span class="metric" :data-level="metrics.cpuPercent >= 0 ? metricSeverity(metrics.cpuPercent) : 'normal'">
          <Cpu :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ cpuText }}</span>
          <span class="meter" aria-hidden="true"><span class="fill" :style="{ width: cpuPct + '%' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.memTotal > 0"
        :text="t('内存：{0}（{1}%）', formatBytePair(metrics.memUsed, metrics.memTotal), metrics.memPercent.toFixed(1))"
        side="top"
      >
        <span class="metric" :data-level="metricSeverity(metrics.memPercent)">
          <MemoryStick :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ formatBytePair(metrics.memUsed, metrics.memTotal) }}</span>
          <span class="meter" aria-hidden="true"><span class="fill" :style="{ width: memPct + '%' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.diskTotal > 0"
        :text="t('根分区 /：{0}（{1}%）', formatBytePair(metrics.diskUsed, metrics.diskTotal), metrics.diskPercent.toFixed(1))"
        side="top"
      >
        <span class="metric" :data-level="metricSeverity(metrics.diskPercent)">
          <HardDrive :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ Math.round(metrics.diskPercent) }}%</span>
          <span class="meter" aria-hidden="true"><span class="fill" :style="{ width: diskPct + '%' }" /></span>
        </span>
      </AppTooltip>

      <AppTooltip
        v-if="metrics.netRxPerSec >= 0"
        :text="t('网络：下行 {0} · 上行 {1}', formatRate(metrics.netRxPerSec), formatRate(metrics.netTxPerSec))"
        side="top"
      >
        <span class="metric net">
          <ArrowDownUp :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">↓{{ formatRate(metrics.netRxPerSec) }} ↑{{ formatRate(metrics.netTxPerSec) }}</span>
        </span>
      </AppTooltip>

      <AppTooltip
        :text="
          uptimeText
            ? t('平均负载：{0} / {1} / {2} · 运行 {3}', metrics.load1.toFixed(2), metrics.load5.toFixed(2), metrics.load15.toFixed(2), uptimeText)
            : t('平均负载：{0} / {1} / {2}', metrics.load1.toFixed(2), metrics.load5.toFixed(2), metrics.load15.toFixed(2))
        "
        side="top"
      >
        <span class="metric load">
          <Gauge :size="13" class="m-icon" aria-hidden="true" />
          <span class="m-val">{{ metrics.load1.toFixed(2) }} {{ metrics.load5.toFixed(2) }} {{ metrics.load15.toFixed(2) }}</span>
        </span>
      </AppTooltip>
    </template>
    <template v-else>
      <Activity :size="13" class="m-icon" aria-hidden="true" />
      <span class="m-muted">{{ t('正在采集服务器资源…') }}</span>
    </template>

    <div class="m-actions">
      <AppTooltip :text="t('刷新资源数据')" side="top">
        <button
          type="button"
          class="m-btn"
          :aria-label="t('刷新资源数据')"
          :disabled="loading"
          @click="poll(true)"
        >
          <RefreshCw :size="12" :class="{ spin: loading }" aria-hidden="true" />
        </button>
      </AppTooltip>
      <AppTooltip :text="t('隐藏资源监控栏')" side="top">
        <button type="button" class="m-btn" :aria-label="t('隐藏资源监控栏')" @click="emit('close')">
          <X :size="12" aria-hidden="true" />
        </button>
      </AppTooltip>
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
  margin-top: 4px;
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
.fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
}
.metric[data-level='warn'] .fill {
  background: var(--broadcast);
}
.metric[data-level='high'] .fill {
  background: var(--error);
}
.metric[data-level='high'] .m-val {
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
@media (prefers-reduced-motion: no-preference) {
  .fill {
    transition: width 220ms var(--ease);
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
@container (width < 600px) {
  .metric.load {
    display: none;
  }
}
@container (width < 460px) {
  .metric.net {
    display: none;
  }
}
@container (width < 340px) {
  .meter {
    display: none;
  }
}
</style>
