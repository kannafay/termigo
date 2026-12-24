<script setup lang="ts">
import { t, type Message } from '../i18n.ts'
import { fail, useErrorMessage } from '../errors'
import { shallowRef, useTemplateRef } from 'vue'
import { Download, FileDown, FileJson, Upload } from 'lucide-vue-next'
import { Config, Hosts, type Host } from '../desktop'
import { applyConfig, exportConfig, maxBackupSize, readConfig, type Backup } from '../configuration'
import AppDialog from './ui/AppDialog.vue'
import AppCheckbox from './ui/AppCheckbox.vue'

const props = defineProps<{ groups: string[]; hosts?: Host[] }>()
const emit = defineEmits<{ imported: [items: Host[], preferences?: Backup['preferences']]; importSsh: [] }>()
const busy = defineModel<boolean>('busy', { required: true })
const picker = useTemplateRef('picker')
const error = useErrorMessage()
const notice = shallowRef<Message>()
const restore = shallowRef(true)
const pending = shallowRef<{
  name: string
  data: Backup
  result: Awaited<ReturnType<typeof Hosts.ImportHosts>>
}>()

async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = undefined
  try {
    await work()
  } catch (e) {
    error.value = e
  } finally {
    busy.value = false
  }
}

function download() {
  void run(async () => {
    if (!props.hosts) return
    const saved = await Config.SaveBackup(exportConfig(props.hosts, props.groups, localStorage))
    if (saved) notice.value = '配置已导出'
  })
}

function preview() {
  const input = picker.value!
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  void run(async () => {
    if (file.size > maxBackupSize) fail('配置文件不能超过 8 MiB')
    const data = readConfig(await file.text())
    const result = await Hosts.ImportHosts(JSON.stringify(data.hosts), false)
    restore.value = true
    pending.value = { name: file.name, data, result }
  })
}

function accept() {
  const transfer = pending.value
  if (!transfer) return
  void run(async () => {
    const { result, data } = transfer
    const occupied = new Set((result.hosts ?? []).map((item) => item.group))
    const empty = [...new Set([...props.groups, ...data.groups])].filter((name) => !occupied.has(name))
    const prefs = restore.value ? data.preferences : undefined
    const merged = await applyConfig(localStorage, empty, prefs, () =>
      Hosts.ImportHosts(JSON.stringify(data.hosts), true),
    )
    emit('imported', merged.hosts ?? [], prefs)
    pending.value = undefined
    notice.value = '配置已导入'
  })
}
function cancel() {
  pending.value = undefined
  error.value = ''
}
</script>

<template>
  <div class="transfer">
    <div class="card">
      <div class="row">
        <div>
          <h3>{{ t('导出配置') }}</h3>
          <p>{{ t('将主机、分组和偏好设置保存为 JSON 文件。') }}</p>
        </div>
        <button class="button compact-btn" :disabled="busy || !hosts" @click="download">
          <Download :size="15" />{{ t('导出') }}
        </button>
      </div>
      <div class="row">
        <div>
          <h3>{{ t('导入配置') }}</h3>
          <p>{{ t('预览后合并主机和分组，保留已有主机。') }}</p>
        </div>
        <input ref="picker" type="file" accept=".json,application/json" hidden @change="preview" />
        <button class="button compact-btn" :disabled="busy || !hosts" @click="picker?.click()">
          <Upload :size="15" />{{ t('导入') }}
        </button>
      </div>
      <div class="row">
        <div>
          <h3>{{ t('导入 ~/.ssh/config') }}</h3>
          <p>{{ t('扫描本机 SSH 配置文件，预览并选择主机导入。') }}</p>
        </div>
        <button class="button compact-btn" :disabled="busy || !hosts" @click="emit('importSsh')">
          <FileDown :size="15" />{{ t('导入') }}
        </button>
      </div>
    </div>
    <p class="note">{{ t('配置文件为明文，包含主机地址和用户名。不会导出密码、私钥及其路径、连接历史或命令片段。') }}</p>
    <p v-if="!hosts" class="warning" role="alert">{{ t('请先加载主机库') }}</p>
    <p v-else-if="error && !pending" class="warning" role="alert">{{ error }}</p>
    <p v-else-if="notice" class="success" role="status">{{ t(notice) }}</p>
  </div>
  <AppDialog
    :open="!!pending"
    :title="t('导入配置')"
    :icon="FileJson"
    :busy="busy"
    :error="error"
    @close="cancel"
  >
    <div v-if="pending" class="summary">
      <bdi>{{ pending.name }}</bdi>
      <p>{{ t('新增 {0} 台主机，跳过 {1} 台重复主机。', pending.result.added, pending.result.skipped) }}</p>
      <p v-if="pending.result.keys" class="warning">{{ t('{0} 台主机将改用密码认证，请重新选择私钥。', pending.result.keys) }}</p>
      <AppCheckbox v-model="restore" :disabled="busy">{{ t('覆盖本机偏好设置') }}</AppCheckbox>
    </div>
    <template #actions>
      <button class="button" data-autofocus :disabled="busy" @click="cancel">{{ t('取消') }}</button>
      <button class="button primary" :disabled="busy" @click="accept">{{ t('确认导入') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.transfer,
.summary {
  display: grid;
  align-content: start;
  gap: 14px;
}
.card {
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
  overflow: hidden;
}
.row {
  display: flex;
  gap: var(--field-gap);
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
}
.row + .row {
  border-top: 1px solid var(--separator);
}
.row h3 {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
  margin-bottom: 3px;
}
.row p,
.note,
.summary bdi {
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  font-size: 13px;
}
.summary {
  justify-items: start;
}
.success {
  color: var(--accent);
}
</style>
