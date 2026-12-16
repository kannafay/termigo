<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { X } from 'lucide-vue-next'
import type { ProjectDebug } from '../composables/useProjectDebug'
import AppTabs from './ui/AppTabs.vue'
import AppTooltip from './ui/AppTooltip.vue'
import DebugVariable from './DebugVariable.vue'

const { debug } = defineProps<{ debug: ProjectDebug }>()
const { phase, target, panel, output, scopes, frames, frame, error, reason, inspecting } = debug
const views = [
  { value: 'variables', get label() { return t('变量') } },
  { value: 'stack', get label() { return t('调用栈') } },
  { value: 'output', get label() { return t('输出') } },
] as const
const status = computed(
  () =>
    ({
      idle: '',
      starting: t('正在启动…'),
      running: t('运行中'),
      paused: t('已暂停'),
      stopping: t('正在停止…'),
      ended: t('调试结束'),
    })[phase.value],
)
const tail = useTemplateRef('tail')
watch(
  [output, panel, tail],
  async () => {
    if (panel.value !== 'output') return
    await nextTick()
    tail.value?.scrollIntoView({ block: 'nearest' })
  },
  { flush: 'post' },
)
</script>

<template>
  <section class="debug-panel" :aria-label="t('调试面板')">
    <AppTabs v-model="panel" :items="views" :label="t('调试视图')">
      <template #actions>
        <AppTooltip :text="[target?.program, status, reason].filter(Boolean).join('\n')" side="top">
          <span class="status truncate" role="status" :class="phase">{{ status }}</span>
        </AppTooltip>
        <AppTooltip v-if="phase === 'ended'" :text="t('关闭调试面板')" side="top">
          <button class="icon-btn" :aria-label="t('关闭调试面板')" @click="debug.reset"><X :size="14" /></button>
        </AppTooltip>
      </template>
      <template #default="{ value }">
        <div class="content">
          <p v-if="error" class="warning" role="alert">{{ error }}</p>
          <template v-if="value === 'output'">
            <pre v-if="output">{{output}}<span ref="tail"></span></pre>
            <p v-else-if="!error">{{ phase === 'starting' ? t('正在启动调试器…') : t('暂无输出') }}</p>
          </template>
          <p v-else-if="phase !== 'paused' && !error">
            {{ t('暂停后可查看{0}', value === 'variables' ? t('变量') : t('调用栈')) }}
          </p>
          <template v-else-if="value === 'stack'">
            <button
              class="stack"
              v-for="item in frames"
              :key="item.id"
              :aria-current="item === frame ? 'true' : undefined"
              @click="debug.selectFrame(item)"
            >
              <bdi class="truncate">{{ item.name }}</bdi>
              <AppTooltip :text="item.source?.path || item.name" side="top"
                ><bdi class="source truncate"
                  >{{ item.source?.name || item.source?.path?.split('/').at(-1)
                  }}{{ item.line > 0 ? ':' + item.line : '' }}</bdi
                ></AppTooltip
              >
            </button>
          </template>
          <template v-else>
            <p v-if="reason" class="reason">{{ reason }}</p>
            <p v-if="inspecting">{{ t('正在读取变量…') }}</p>
            <p v-else-if="!scopes.length && !error">{{ t('无可用变量') }}</p>
            <DebugVariable
              v-for="scope in scopes"
              :key="scope.variablesReference"
              :item="scope"
              :load="debug.variables"
            />
          </template>
        </div>
      </template>
    </AppTabs>
  </section>
</template>

<style scoped>
.debug-panel {
  display: flex;
  flex-direction: column;
  flex: none;
  height: clamp(122px, 34%, 260px);
  min-height: 0;
  margin: 0;
  font-size: 13px;
  color: var(--muted);
  --control-height: 28px;
  container-type: inline-size;
}
.status {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  margin-right: 6px;
}
.status::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.status.running {
  color: var(--code-string);
}
.status.paused {
  color: var(--debug-paused);
}
.content {
  padding: 6px 0;
  min-width: 0;
}
p {
  font-size: 12px;
  padding: 4px 6px;
  overflow-wrap: anywhere;
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
  font: 12px/19px var(--mono);
  color: var(--label);
  padding-inline: 6px;
}
.reason {
  color: var(--debug-paused);
}
.stack {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  justify-content: space-between;
  padding: 5px 8px;
  font: 12px/18px var(--mono);
  border-radius: 6px;
  color: var(--label);
}
.stack:hover {
  background: var(--hover);
}
.stack[aria-current] {
  color: var(--accent-hover);
  background: var(--accent-soft);
}
.source {
  max-width: 50%;
  color: var(--muted);
}
@container (width<284px) {
  .status {
    font-size: 0;
    gap: 0;
  }
}
</style>
