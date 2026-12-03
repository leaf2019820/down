<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { FileItem } from '@/types'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

const files = ref<FileItem[]>([])
const selected = ref<Set<number>>(new Set())
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    files.value = await api.get<FileItem[]>('/api/trash')
    selected.value = new Set()
  } catch (e: any) {
    toast.error(e.message || '加载失败')
  } finally {
    loading.value = false
  }
}

function toggle(id: number) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}

function toggleAll() {
  selected.value = selected.value.size === files.value.length
    ? new Set()
    : new Set(files.value.map((f) => f.id))
}

async function restore(ids: number[]) {
  if (ids.length === 0) return
  try {
    const res = await api.post<{ count: number }>('/api/trash/restore', { ids })
    toast.success(`已恢复 ${res.count} 个文件`)
    await load()
  } catch (e: any) {
    toast.error(e.message || '恢复失败')
  }
}

async function emptyTrash() {
  if (!confirm('确定清空回收站？文件将被永久删除')) return
  try {
    const res = await api.del<{ count: number }>('/api/trash')
    toast.success(`已清空，删除 ${res.count} 个文件`)
    await load()
  } catch (e: any) {
    toast.error(e.message || '清空失败')
  }
}

onMounted(load)
</script>

<template>
  <div class="container">
    <div class="glass panel">
      <header class="head">
        <h2>回收站</h2>
        <span class="badge">{{ files.length }}</span>
        <span class="spacer"></span>
        <button v-if="selected.size > 0" class="btn btn-sm" @click="restore([...selected])">
          恢复选中 ({{ selected.size }})
        </button>
        <button v-if="files.length > 0" class="btn btn-sm btn-danger" @click="emptyTrash">清空回收站</button>
      </header>

      <p v-if="loading" class="empty">加载中…</p>
      <p v-else-if="files.length === 0" class="empty">回收站是空的</p>

      <template v-else>
        <label class="select-all">
          <input type="checkbox" :checked="selected.size === files.length" @change="toggleAll" />
          全选
        </label>

        <div class="list">
          <div v-for="f in files" :key="f.id" class="row">
            <input type="checkbox" :checked="selected.has(f.id)" @change="toggle(f.id)" />
            <span class="name" :title="f.filename">{{ f.filename }}</span>
            <span class="muted small">{{ formatBytes(f.size) }}</span>
            <span class="muted small">删除于 {{ formatDate(f.deleted_at) }}</span>
            <button class="btn btn-sm" @click="restore([f.id])">恢复</button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.panel { padding: var(--space-4); display: flex; flex-direction: column; gap: var(--space-3); }
.head { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; }
.head h2 { font-size: var(--font-lg); }
.select-all { display: flex; align-items: center; gap: 8px; font-size: var(--font-sm); color: var(--color-text-muted); }
.list { display: flex; flex-direction: column; }
.row { display: flex; align-items: center; gap: var(--space-3); padding: 10px 0; border-bottom: 1px solid rgba(255,255,255,.08); flex-wrap: wrap; }
.name { flex: 1; min-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.small { font-size: var(--font-xs); }
</style>
