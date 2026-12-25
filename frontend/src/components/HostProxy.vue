<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef } from 'vue'
import { Globe, Network, Shield, Waypoints, Zap } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import JumpPicker from './JumpPicker.vue'
import type { Host } from '../desktop'
import { hostJumpChain, validateJumpSelection, wouldCreateJumpCycle } from '../hosts/jumpChain'
import { formatGlobalProxyEndpoint, globalProxy } from '../proxy'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host; hosts: Host[] }>()
const selected = shallowRef<string[]>(hostJumpChain(props.initial))
const candidates = computed(() =>
  props.hosts.filter((h) => !wouldCreateJumpCycle(props.hosts, props.initial.id, h.id)),
)
const validation = computed(() => validateJumpSelection(props.hosts, props.initial.id, selected.value))
const proxy = props.initial.proxy
const kind = shallowRef(selected.value.length ? 'jump' : proxy?.type || 'global')
const address = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.address ?? '') : '')
const port = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.port ?? 0) : 0)
const user = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.user ?? '') : '')
const endpoint = useTemplateRef('endpoint')
const issue = shallowRef('')
const modes = [
  { get label() { return t('跟随全局') }, value: 'global', icon: Globe },
  { get label() { return t('直连') }, value: 'direct', icon: Zap },
  { label: 'HTTP', value: 'http', icon: Network },
  { label: 'SOCKS5', value: 'socks5', icon: Shield },
  { get label() { return t('跳板机') }, value: 'jump', icon: Waypoints },
]
const globalActiveEndpoint = computed(() =>
  globalProxy.value.type && globalProxy.value.applySsh ? formatGlobalProxyEndpoint(globalProxy.value) : '',
)

function select(value: string) {
  if (
    (value === 'http' || value === 'socks5') &&
    (!port.value || port.value === (kind.value === 'http' ? 8080 : 1080))
  )
    port.value = value === 'http' ? 8080 : 1080
  kind.value = value
  issue.value = ''
  endpoint.value?.reset()
}

function prepare() {
  if (kind.value === 'global') return { proxy: undefined, jumpId: '', jumpIds: undefined }
  if (kind.value === 'direct') {
    return { proxy: { type: 'direct', address: '', port: 0, user: '' }, jumpId: '', jumpIds: undefined }
  }
  if (kind.value === 'jump') {
    if (!selected.value.length) {
      issue.value = 'jump'
      return null
    }
    if (!validation.value.ok) {
      issue.value = validation.value.reason
      return null
    }
    return {
      proxy: undefined,
      jumpId: selected.value[0]!,
      jumpIds: selected.value.length > 1 ? [...selected.value] : undefined,
    }
  }
  if (!endpoint.value?.validate()) {
    issue.value = ''
    return null
  }
  if (
    (kind.value === 'http' && user.value.includes(':')) ||
    new TextEncoder().encode(user.value).length > 255 ||
    /\p{Cc}/u.test(user.value)
  ) {
    issue.value = 'user'
    return null
  }
  return {
    proxy: { type: kind.value, address: address.value, port: port.value, user: user.value },
    jumpId: '',
    jumpIds: undefined,
  }
}
defineExpose({ prepare })
</script>

<template>
  <div class="proxy-panel form">
    <div class="field">
      <span>{{ t('代理类型') }}</span>
      <SegmentedControl :model-value="kind" :label="t('代理类型')" :items="modes" @update:model-value="select" />
    </div>
    <div v-if="kind === 'global'" class="global-summary">
      <div class="summary-head">
        <span class="summary-dot" :data-active="globalActiveEndpoint ? '' : undefined" aria-hidden="true" />
        <span class="summary-title">
          {{
            globalActiveEndpoint
              ? t('当前全局代理：{0}', globalActiveEndpoint)
              : t('当前未开启全局 SSH 代理，将直接连接目标主机')
          }}
        </span>
      </div>
      <p class="summary-hint">
        {{
          globalActiveEndpoint && globalProxy.bypassLocal
            ? t('已开启本机与局域网直连，内网地址会自动跳过代理。')
            : t('可在「设置 → 代理」中统一配置全局代理。')
        }}
      </p>
    </div>
    <p v-else-if="kind === 'direct'" class="notice">{{ t('强制直接连接目标主机，忽略全局代理设置。') }}</p>
    <template v-else-if="kind === 'jump'">
      <p v-if="!candidates.length" class="notice">{{ t('请先在主机库添加可用的跳板机。') }}</p>
      <template v-else>
        <JumpPicker
          :hosts="candidates"
          :all-hosts="hosts"
          :current-id="initial.id"
          v-model="selected"
          @update:model-value="issue = ''"
        />
        <span v-if="issue === 'jump'" class="warning" role="alert">{{ t('请选择跳板机') }}</span>
        <span v-else-if="issue === 'cycle'" class="warning" role="alert">{{ t('跳板机配置存在循环引用') }}</span>
        <span v-else-if="issue === 'duplicate'" class="warning" role="alert">{{ t('跳板链中不能包含重复的跳板机') }}</span>
        <span v-else-if="issue === 'limit'" class="warning" role="alert">{{ t('跳板链最多支持 8 级') }}</span>
        <span v-else-if="issue === 'missing'" class="warning" role="alert">{{ t('跳板机已不存在，请重新选择') }}</span>
      </template>
    </template>
    <ScrollArea v-else class="fields-scroll" padding="2px 24px 12px" fade>
      <div class="fields">
        <EndpointFields ref="endpoint" :label="t('代理地址')" v-model:address="address" v-model:port="port" />
        <label>
          {{ t('代理用户名') }}
          <input
            v-model.trim="user"
            maxlength="255"
            spellcheck="false"
            :placeholder="t('无需认证时留空')"
            :aria-invalid="issue === 'user'"
            @input="issue = ''"
          />
          <span v-if="issue === 'user'" class="warning" role="alert">{{ t('请输入有效的代理用户名') }}</span>
        </label>
      </div>
    </ScrollArea>
  </div>
</template>

<style scoped>
.proxy-panel {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 10px 24px 12px;
}
.proxy-panel > .field,
.proxy-panel > .warning,
.notice,
.global-summary {
  flex: none;
}
.notice {
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.global-summary {
  display: grid;
  gap: 4px;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.summary-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.summary-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
}
.summary-dot[data-active] {
  background: var(--status-connected);
}
.summary-title {
  color: var(--ink);
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}
.summary-hint {
  margin: 0;
  padding-inline-start: 15px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
.fields-scroll {
  flex: 1;
  min-height: 0;
  margin: -2px -24px -12px;
}
.fields {
  display: grid;
  gap: var(--field-gap);
  align-content: start;
}
</style>
