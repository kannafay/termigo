<script setup lang="ts">
import { reactive } from 'vue'
import { Star } from 'lucide-vue-next'
import type { Host } from '../desktop'

const props = defineProps<{ initial: Host; busy: boolean; groups: string[] }>()
defineEmits<{ save: [host: Host]; cancel: [] }>()
const form = reactive({ ...props.initial })
</script>

<template>
  <form class="form" @submit.prevent="$emit('save', { ...form })">
    <div class="flex gap-3">
      <label class="grow min-w-0"
        >主机地址<input v-model.trim="form.address" placeholder="IP 地址或域名" required maxlength="253"
      /></label>
      <label class="w-24 shrink-0"
        >端口<input v-model.number="form.port" type="number" required min="1" max="65535"
      /></label>
    </div>
    <label>用户名<input v-model.trim="form.user" placeholder="SSH 登录用户" maxlength="64" required /></label>
    <label>名称<input v-model.trim="form.name" placeholder="默认使用主机地址" maxlength="80" /></label>
    <label
      >分组<input v-model.trim="form.group" list="groups" placeholder="输入或选择分组" maxlength="40"
    /></label>
    <datalist id="groups"><option v-for="g in groups" :key="g" :value="g" /></datalist>
    <div class="actions">
      <button
        type="button"
        class="favorite"
        :aria-pressed="form.favorite"
        @click="form.favorite = !form.favorite"
      >
        <Star :fill="form.favorite ? 'currentColor' : 'none'" /> 收藏
      </button>
      <button type="button" class="button" @click="$emit('cancel')">取消</button>
      <button class="button primary" :disabled="busy" type="submit">保存</button>
    </div>
  </form>
</template>

<style scoped>
.form {
  display: grid;
  gap: 16px;
}
label {
  display: grid;
  gap: 7px;
  color: #c3c5d8;
}
input {
  width: 100%;
  min-width: 0;
  height: 37px;
  border: 1px solid #414452;
  background: #191b24;
  padding: 0 10px;
  border-radius: 7px;
  color: var(--ink);
}
input:focus {
  outline: none;
  border-color: var(--accent);
}
.favorite {
  margin-right: auto;
  display: flex;
  align-items: center;
  gap: 6px;
  color: #b2b5c8;
}
.favorite[aria-pressed='true'] {
  color: #ffc96b;
}
.actions {
  margin-top: 8px;
}
</style>
