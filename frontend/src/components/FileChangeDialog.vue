<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { FilePlus2, FolderPlus, LockKeyhole, Pencil, Trash2 } from 'lucide-vue-next'
import { deleteDescription, selectionEnd, type FileEdit } from '../composables/fileActions'
import { parsePermissions } from '../composables/filePermissions'
import { Sessions, message } from '../desktop'
import FilePermissions from './FilePermissions.vue'
import AppDialog from './ui/AppDialog.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = defineProps<{ edit?: FileEdit }>()
const emit = defineEmits<{ close: []; changed: [name: string]; refresh: [] }>()
const name = shallowRef('')
const permissions = shallowRef('')
const error = shallowRef('')
const busy = shallowRef(false)
const input = useTemplateRef('input')
let highlighted = false
// Keep the previous content while the dialog fades out.
const target = computed<FileEdit | undefined>((previous) => props.edit ?? previous)
const deleting = computed(() => target.value?.action === 'delete')
const renaming = computed(() => target.value?.action === 'rename')
const changingMode = computed(() => target.value?.action === 'permissions')
const headings = {
  file: { get title() { return t('新建文件') }, icon: FilePlus2, get submit() { return t('新建') } },
  directory: { get title() { return t('新建文件夹') }, icon: FolderPlus, get submit() { return t('新建') } },
  rename: { get title() { return t('重命名') }, icon: Pencil, get submit() { return t('重命名') } },
  permissions: { get title() { return t('文件权限') }, icon: LockKeyhole, get submit() { return t('保存') } },
}
const heading = computed(() => {
  const action = target.value?.action
  return headings[action && action !== 'delete' ? action : 'file']
})
const original = computed(() => target.value?.items[0])
const canSubmit = computed(() => {
  if (busy.value) return false
  if (!changingMode.value) return true
  const previous = original.value?.permissions
  const mode = parsePermissions(permissions.value, previous)
  return !!previous && mode !== undefined && mode !== Number.parseInt(previous, 8)
})

watch(
  () => props.edit,
  (edit) => {
    highlighted = false
    if (!edit) return
    name.value = edit.action === 'rename' ? edit.items[0]!.name : ''
    permissions.value = edit.action === 'permissions' ? (edit.items[0]!.permissions ?? '') : ''
    error.value = ''
  },
)

function highlight() {
  if (highlighted) return
  highlighted = true
  if (renaming.value && original.value) input.value?.setSelectionRange(0, selectionEnd(original.value))
}

async function submit() {
  const edit = props.edit
  if (!edit || !canSubmit.value) return
  if (changingMode.value && !edit.session) return
  if (!deleting.value && !changingMode.value && !name.value.trim()) {
    error.value = t('请输入名称')
    input.value?.focus()
    return
  }
  if (renaming.value && name.value === original.value?.name) return emit('close')
  busy.value = true
  error.value = ''
  const { action, path, items, session } = edit
  const request = { action, path, items, name: name.value, permissions: permissions.value || undefined }
  try {
    if (session === undefined) await Sessions.ChangeLocal(request)
    else await Sessions.ChangeRemote(session, request)
    emit('changed', action === 'permissions' ? items[0]!.name : request.name)
  } catch (e) {
    error.value = message(e)
    if (deleting.value || changingMode.value) emit('refresh')
    else input.value?.focus()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ConfirmDialog
    :open="!!edit && edit.action === 'delete'"
    :title="t('确认删除')"
    :icon="Trash2"
    :description="target && target.action === 'delete' ? deleteDescription(target) : ''"
    :confirm-label="t('删除')"
    :error="error"
    :busy="busy"
    @close="emit('close')"
    @confirm="submit"
  />
  <AppDialog
    :open="!!edit && edit.action !== 'delete'"
    :width="changingMode ? 480 : 440"
    :title="heading.title"
    :icon="heading.icon"
    :busy="busy"
    @close="emit('close')"
  >
    <form class="form" @submit.prevent="submit">
      <FilePermissions
        v-if="changingMode && original"
        v-model="permissions"
        :item="original"
        :busy="busy"
        @update:model-value="error = ''"
      />
      <label v-else>
        {{ t('名称') }}
        <input
          ref="input"
          v-model="name"
          autocomplete="off"
          spellcheck="false"
          data-autofocus
          :readonly="busy"
          :aria-invalid="!!error"
          @focus="highlight"
          @input="error = ''"
        />
        <span v-if="error" class="warning" role="alert">{{ error }}</span>
      </label>
      <span v-if="changingMode && error" class="warning" role="alert">{{ error }}</span>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="emit('close')">{{ t('取消') }}</button>
        <button type="submit" class="button primary" :disabled="!canSubmit">
          {{ busy ? t('处理中…') : heading.submit }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>
