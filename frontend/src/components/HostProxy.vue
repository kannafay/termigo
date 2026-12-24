<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef } from 'vue'
import { Globe, Shield, Waypoints, Zap } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import JumpPicker from './JumpPicker.vue'
import type { Host } from '../desktop'
import { hostJumpChain, validateJumpSelection, wouldCreateJumpCycle } from '../hosts/jumpChain'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host; hosts: Host[] }>()
const selected = shallowRef<string[]>(hostJumpChain(props.initial))
const candidates = computed(() =>
  props.hosts.filter((h) => !wouldCreateJumpCycle(props.hosts, props.initial.id, h.id)),
)
const validation = computed(() => validateJumpSelection(props.hosts, props.initial.id, selected.value))
const proxy = props.initial.proxy
const kind = shallowRef(selected.value.length ? 'jump' : proxy?.type || 'direct')
const address = shallowRef(proxy?.address ?? '')
const port = shallowRef(proxy?.port ?? 0)
const user = shallowRef(proxy?.user ?? '')
const endpoint = useTemplateRef('endpoint')
const issue = shallowRef('')
const modes = [
  { get label() { return t('直连') }, value: 'direct', icon: Zap },
  { label: 'HTTP', value: 'http', icon: Globe },
  { label: 'SOCKS5', value: 'socks5', icon: Shield },
  { get label() { return t('跳板机') }, value: 'jump', icon: Waypoints },
]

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
  if (kind.value === 'direct') return { proxy: undefined, jumpId: '', jumpIds: undefined }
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
    <p v-if="kind === 'direct'" class="notice">{{ t('直接连接目标主机。') }}</p>
    <template v-if="kind === 'jump'">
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
    <ScrollArea v-else-if="kind !== 'direct'" class="fields-scroll" padding="2px 24px 12px" fade>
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
.notice {
  flex: none;
}
.notice {
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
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
