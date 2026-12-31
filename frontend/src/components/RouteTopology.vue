<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { ArrowRight, Gauge, Globe, Laptop, LoaderCircle, Server, Waypoints } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { Sessions, type Host } from '../desktop'
import { hostLatencyTone, type HostLatencyState } from '../hosts/latency'
import type { RouteHop } from '../hosts/topology'

const props = defineProps<{
  hops: RouteHop[]
}>()

const testing = shallowRef(false)
const localLatencies = reactive<Record<string, HostLatencyState>>({})

const probeableHosts = computed(() => {
  const seen = new Set<string>()
  const out: Host[] = []
  for (const hop of props.hops) {
    if (hop.host?.id && !seen.has(hop.host.id)) {
      seen.add(hop.host.id)
      out.push(hop.host)
    }
  }
  return out
})

let probeRun = 0

watch(
  () => props.hops.map((h) => h.id).join('|'),
  () => {
    probeRun++
    testing.value = false
    for (const key of Object.keys(localLatencies)) {
      delete localLatencies[key]
    }
  },
)

async function probeChain() {
  if (testing.value || !probeableHosts.value.length) return
  testing.value = true
  const run = ++probeRun
  const targets = probeableHosts.value
  for (const h of targets) {
    localLatencies[h.id] = { latencyMs: 0, testing: true, updatedAt: 0 }
  }
  try {
    const results = (await Sessions.ProbeHosts([...targets])) ?? []
    if (run !== probeRun) return
    const now = Date.now()
    for (const res of results) {
      if (!res.hostId) continue
      localLatencies[res.hostId] = {
        latencyMs: res.latencyMs,
        banner: res.banner,
        error: res.error,
        testing: false,
        updatedAt: now,
      }
    }
  } catch {
    if (run !== probeRun) return
    const now = Date.now()
    for (const h of targets) {
      localLatencies[h.id] = { latencyMs: -1, error: '测速失败', testing: false, updatedAt: now }
    }
  } finally {
    if (run === probeRun) testing.value = false
  }
}

function hopIcon(kind: RouteHop['kind']) {
  if (kind === 'local') return Laptop
  if (kind === 'proxy') return Globe
  if (kind === 'jump') return Waypoints
  return Server
}

function hopLabel(hop: RouteHop): string {
  if (hop.kind === 'local') return t('本机')
  if (hop.label === '全局代理') return t('全局代理')
  if (hop.label === '代理节点') return t('代理节点')
  if (hop.label === '目标主机') return t('目标主机')
  return hop.label
}

function hopLatency(hop: RouteHop) {
  return hop.host?.id ? localLatencies[hop.host.id] : undefined
}
</script>

<template>
  <div class="topology-card">
    <div class="topo-head">
      <span class="topo-title">{{ t('连接链路') }}</span>
      <button
        v-if="probeableHosts.length"
        type="button"
        class="topo-probe-btn"
        :disabled="testing"
        @click="probeChain"
      >
        <LoaderCircle v-if="testing" :size="12" class="loading-spin" aria-hidden="true" />
        <Gauge v-else :size="12" aria-hidden="true" />
        {{ t('链路测速') }}
      </button>
    </div>
    <div class="topo-chain">
      <template v-for="(hop, idx) in hops" :key="hop.id">
        <ArrowRight v-if="idx > 0" :size="13" class="topo-arrow" aria-hidden="true" />
        <div class="topo-node" :data-kind="hop.kind">
          <div class="node-top">
            <component :is="hopIcon(hop.kind)" :size="12" class="node-icon" aria-hidden="true" />
            <span class="node-label truncate">{{ hopLabel(hop) }}</span>
            <span
              v-if="hopLatency(hop)?.testing"
              class="hop-ms"
              data-tone="testing"
            >
              <LoaderCircle :size="10" class="loading-spin" aria-hidden="true" />
            </span>
            <span
              v-else-if="hopLatency(hop)?.latencyMs"
              class="hop-ms"
              :data-tone="hostLatencyTone(hopLatency(hop)?.latencyMs)"
            >
              {{ hopLatency(hop)!.latencyMs > 0 ? `${hopLatency(hop)!.latencyMs}ms` : t('超时') }}
            </span>
          </div>
          <span v-if="hop.endpoint" class="node-endpoint truncate">{{ hop.endpoint }}</span>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.topology-card {
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--group-surface);
}
.topo-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.topo-title {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--muted);
}
.topo-probe-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 11.5px;
  color: var(--accent);
  background: var(--accent-soft);
}
.topo-probe-btn:enabled:hover {
  background: color-mix(in srgb, var(--accent) 20%, transparent);
}
.topo-chain {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.topo-arrow {
  flex: none;
  color: var(--placeholder);
}
.topo-node {
  display: flex;
  flex-direction: column;
  gap: 1px;
  max-width: 170px;
  padding: 5px 8px;
  border-radius: 7px;
  border: 1px solid var(--group-divider);
  background: var(--panel);
}
.topo-node[data-kind='target'] {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--group-divider));
}
.node-top {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.node-icon {
  flex: none;
  color: var(--muted);
}
.topo-node[data-kind='jump'] .node-icon,
.topo-node[data-kind='target'] .node-icon {
  color: var(--accent);
}
.node-label {
  font-size: 12px;
  color: var(--ink);
}
.node-endpoint {
  font: 10.5px/1.2 var(--mono);
  color: var(--muted);
  padding-left: 17px;
}
.hop-ms {
  flex: none;
  font: 10.5px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  padding: 1px 4px;
  border-radius: 4px;
}
.hop-ms[data-tone='good'] {
  color: var(--status-connected);
  background: color-mix(in srgb, var(--status-connected) 14%, transparent);
}
.hop-ms[data-tone='warn'] {
  color: var(--broadcast);
  background: var(--broadcast-soft);
}
.hop-ms[data-tone='bad'] {
  color: var(--error);
  background: var(--danger-soft);
}
.hop-ms[data-tone='testing'] {
  color: var(--muted);
}
</style>
