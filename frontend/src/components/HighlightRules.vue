<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Check, Highlighter, Pencil, Plus, RotateCcw, Trash2 } from 'lucide-vue-next'
import { activeTheme } from '../appearance'
import {
  compileHighlightRule,
  highlightColors,
  highlightError,
  highlightPalette,
  highlightRules,
  highlightsEnabled,
  isUnsafeHighlightRegex,
  maxHighlightRules,
  maxPatternLength,
  resetHighlightRules,
  saveHighlightRules,
  setHighlightsEnabled,
  type HighlightColor,
  type HighlightRule,
} from '../terminal/highlights'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const editing = shallowRef<HighlightRule | null>()
const pattern = shallowRef('')
const color = shallowRef<HighlightColor>('red')
const regex = shallowRef(false)
const caseSensitive = shallowRef(false)
const issue = shallowRef('')
const issueId = useId()
const patternField = useTemplateRef('patternField')
const resetting = shallowRef(false)

const colorLabels = computed<Record<HighlightColor, string>>(() => ({
  red: t('红色'),
  yellow: t('黄色'),
  green: t('绿色'),
  blue: t('蓝色'),
  cyan: t('青色'),
  magenta: t('紫色'),
}))

const swatches = computed(() =>
  highlightColors.map((name) => ({
    name,
    label: colorLabels.value[name],
    ...highlightPalette(activeTheme.value, name),
  })),
)

const enabledModel = computed({
  get: () => highlightsEnabled.value,
  set: (value: boolean) => {
    setHighlightsEnabled(value)
  },
})

watch(
  () => props.open,
  (open) => {
    if (open) {
      editing.value = undefined
      issue.value = ''
    } else {
      resetting.value = false
    }
  },
)

watch([regex, caseSensitive], () => {
  issue.value = ''
})

function openEditor(rule: HighlightRule | null) {
  editing.value = rule
  pattern.value = rule?.pattern ?? ''
  color.value = rule?.color ?? 'red'
  regex.value = !!rule?.regex
  caseSensitive.value = !!rule?.caseSensitive
  issue.value = ''
  void nextTick(() => patternField.value?.focus())
}

function submit() {
  const value = pattern.value.trim()
  if (!value) {
    issue.value = t('请输入关键词或正则表达式')
    patternField.value?.focus()
    return
  }
  if (value.length > maxPatternLength) {
    issue.value = t('匹配内容不能超过 {0} 个字符', maxPatternLength)
    patternField.value?.focus()
    return
  }
  if (regex.value && isUnsafeHighlightRegex(value)) {
    issue.value = t('正则表达式包含可能导致卡顿的嵌套量词')
    patternField.value?.focus()
    return
  }
  if (!compileHighlightRule({ pattern: value, regex: regex.value, caseSensitive: caseSensitive.value })) {
    issue.value = t('正则表达式语法无效')
    patternField.value?.focus()
    return
  }
  const current = editing.value
  const rule: HighlightRule = {
    id: current?.id ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`,
    pattern: value,
    color: color.value,
    ...(regex.value ? { regex: true } : {}),
    ...(caseSensitive.value ? { caseSensitive: true } : {}),
    enabled: current ? current.enabled : true,
  }
  const next = current
    ? highlightRules.value.map((item) => (item.id === current.id ? rule : item))
    : [rule, ...highlightRules.value]
  if (saveHighlightRules(next, true)) editing.value = undefined
}

function toggleRule(id: string, enabled: boolean) {
  const next = highlightRules.value.map((item) => (item.id === id ? { ...item, enabled } : item))
  saveHighlightRules(next)
}

function removeRule(id: string) {
  const next = highlightRules.value.filter((item) => item.id !== id)
  saveHighlightRules(next)
}

function confirmReset() {
  resetting.value = false
  resetHighlightRules()
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="editing === undefined ? t('关键词高亮') : editing ? t('编辑高亮规则') : t('新建高亮规则')"
    :icon="Highlighter"
    :width="560"
    :error="highlightError"
    @close="emit('close')"
  >
    <form
      v-if="editing !== undefined"
      class="form"
      autocomplete="off"
      @submit.prevent="submit"
      @input="issue = ''"
    >
      <label>
        {{ t('关键词或表达式') }}
        <input
          ref="patternField"
          v-model="pattern"
          data-autofocus
          class="mono"
          :maxlength="maxPatternLength"
          spellcheck="false"
          :placeholder="regex ? 'ERROR|FATAL' : 'ERROR'"
          :aria-invalid="!!issue"
          :aria-describedby="issue ? issueId : undefined"
        />
      </label>
      <div class="field">
        <span>{{ t('高亮颜色') }}</span>
        <div class="swatch-row" role="radiogroup" :aria-label="t('高亮颜色')">
          <button
            v-for="item in swatches"
            :key="item.name"
            type="button"
            role="radio"
            class="swatch-chip"
            :aria-checked="color === item.name"
            :aria-label="item.label"
            :style="{ backgroundColor: item.backgroundColor, color: item.foregroundColor }"
            @click="color = item.name"
          >
            <Check v-if="color === item.name" :size="13" aria-hidden="true" />
            <span>{{ item.label }}</span>
          </button>
        </div>
      </div>
      <div class="options-row">
        <AppCheckbox v-model="regex">{{ t('正则表达式') }}</AppCheckbox>
        <AppCheckbox v-model="caseSensitive">{{ t('区分大小写') }}</AppCheckbox>
      </div>
      <p v-if="issue" :id="issueId" class="warning" role="alert">{{ issue }}</p>
      <div class="actions">
        <button type="button" class="button" @click="editing = undefined">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ t('保存') }}</button>
      </div>
    </form>
    <div v-else class="rules-panel">
      <div class="master-row">
        <span class="master-label">{{ t('启用关键词高亮') }}</span>
        <AppSwitch v-model="enabledModel" :aria-label="t('启用关键词高亮')" />
      </div>
      <div v-if="highlightRules.length" class="rules-card">
        <ScrollArea class="rules-scroll" fade padding="0">
          <div class="rules-list">
            <div v-for="rule in highlightRules" :key="rule.id" class="rule-row" :class="{ muted: !rule.enabled }">
              <span
                class="sample"
                :style="highlightPalette(activeTheme, rule.color)"
              >
                {{ rule.pattern }}
              </span>
              <span v-if="rule.regex" class="badge">{{ t('正则') }}</span>
              <span v-if="rule.caseSensitive" class="badge">Aa</span>
              <div class="rule-actions">
                <AppSwitch
                  :model-value="rule.enabled"
                  :aria-label="t('启用规则 {0}', rule.pattern)"
                  @update:model-value="toggleRule(rule.id, $event)"
                />
                <AppTooltip :text="t('编辑')">
                  <button
                    type="button"
                    class="icon-btn"
                    :aria-label="t('编辑 {0}', rule.pattern)"
                    @click="openEditor(rule)"
                  >
                    <Pencil :size="14" />
                  </button>
                </AppTooltip>
                <AppTooltip :text="t('删除')">
                  <button
                    type="button"
                    class="icon-btn remove"
                    :aria-label="t('删除 {0}', rule.pattern)"
                    @click="removeRule(rule.id)"
                  >
                    <Trash2 :size="14" />
                  </button>
                </AppTooltip>
              </div>
            </div>
          </div>
        </ScrollArea>
      </div>
      <p v-else class="empty" role="status">{{ t('暂无高亮规则') }}</p>
      <div class="actions footer-actions">
        <button type="button" class="text-action reset-btn" @click="resetting = true">
          <RotateCcw :size="14" />{{ t('恢复默认规则') }}
        </button>
        <button
          type="button"
          class="button primary"
          data-autofocus
          :disabled="highlightRules.length >= maxHighlightRules"
          @click="openEditor(null)"
        >
          <Plus />{{ t('添加规则') }}
        </button>
      </div>
    </div>
  </AppDialog>
  <ConfirmDialog
    :open="resetting"
    :icon="RotateCcw"
    :title="t('恢复默认高亮规则？')"
    :description="t('将覆盖当前自定义的关键词高亮规则。')"
    primary
    :confirm-label="t('恢复')"
    @close="resetting = false"
    @confirm="confirmReset"
  />
</template>

<style scoped>
.rules-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.master-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 46px;
  padding: 6px 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.master-label {
  font-size: 13.5px;
  color: var(--ink);
  font-weight: 500;
}
.rules-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.rules-scroll {
  max-height: min(400px, 54vh);
}
.rules-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
}
.rule-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 8px 10px 8px 14px;
}
.rule-row + .rule-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.rule-row:hover {
  background: var(--hover);
}
.rule-row.muted .sample {
  opacity: 0.45;
}
.rule-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.sample {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 2px 8px;
  border-radius: 5px;
  font: 12px/1.6 var(--mono);
}
.badge {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1.4;
  color: var(--label);
  background: var(--hover);
}
.mono {
  font-family: var(--mono);
}
.swatch-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
.swatch-chip {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 32px;
  border-radius: 7px;
  font-size: 12px;
  font-weight: 500;
  border: 1px solid transparent;
}
.swatch-chip[aria-checked='true'] {
  border-color: currentColor;
  box-shadow: 0 0 0 1px currentColor;
}
.options-row {
  display: flex;
  align-items: center;
  gap: 16px;
}
.footer-actions {
  justify-content: space-between;
}
.reset-btn {
  height: var(--control-height);
  padding-inline: 8px;
  border-radius: var(--control-radius);
  font-size: 13px;
  color: var(--muted);
}
.reset-btn:hover {
  color: var(--ink);
  background: var(--hover);
}
.empty {
  padding: 24px 0;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.remove:hover {
  color: var(--error);
  background: var(--danger-soft);
}
</style>
