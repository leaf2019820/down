<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '@/api/client'
import type { FileItem } from '@/types'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

const files = ref<FileItem[]>([])
const selected = ref<Set<number>>(new Set())
const query = ref('')
const kind = ref('')
const sort = ref('newest')
const loading = ref(false)
const previewId = ref<number | null>(null)
const route = useRoute()

const previewFile = computed(() => files.value.find((f) => f.id === previewId.value) || null)

type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'text' | 'other'

function previewKind(file: FileItem): PreviewKind {
  const ct = (file.content_type || '').toLowerCase()
  const name = file.filename.toLowerCase()
  if (ct.startsWith('image/') || /\.(png|jpe?g|gif|webp|svg|bmp|avif)$/.test(name)) return 'image'
  if (ct.startsWith('video/') || /\.(mp4|webm|ogg)$/.test(name)) return 'video'
  if (ct.startsWith('audio/') || /\.(mp3|wav|m4a)$/.test(name)) return 'audio'
  if (ct.includes('pdf') || name.endsWith('.pdf')) return 'pdf'
  if (ct.startsWith('text/') || /\.(txt|md|json|log|csv|xml|ya?ml|go|js|ts|css|html)$/.test(name)) return 'text'
  return 'other'
}

function iconOf(file: FileItem): string {
  switch (previewKind(file)) {
    case 'image': return '🖼'
    case 'video': return '🎬'
    case 'audio': return '🎵'
    case 'pdf': return '📕'
    case 'text': return '📄'
    default: return '📦'
  }
}

const previewUrl = (id: number) => `/api/files/${id}/preview`
const thumbUrl = (id: number) => `/api/files/${id}/thumbnail`

const textContent = ref('')

async function loadText(id: number) {
  try {
    const resp = await fetch(previewUrl(id))
    if (!resp.ok) throw new Error('读取失败')
    const text = await resp.text()
    textContent.value = text.slice(0, 200000)
  } catch {
    textContent.value = '无法预览该文件'
  }
}

async function openPreview(file: FileItem) {
  previewId.value = file.id
  textContent.value = ''
  if (previewKind(file) === 'text') {
    await loadText(file.id)
  }
}

async function load() {
  loading.value = true
  try {
    const params = new URLSearchParams()
    if (query.value) params.set('q', query.value)
    if (kind.value) params.set('kind', kind.value)
    if (sort.value) params.set('sort', sort.value)
    params.set('size', '100')

    const result = await api.get<{ items: FileItem[] }>('/api/files?' + params.toString())
    files.value = result.items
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

async function batchDelete(ids: number[]) {
  if (ids.length === 0) return
  if (!confirm(`确定把选中的 ${ids.length} 个文件移到回收站？`)) return
  try {
    const res = await api.post<{ count: number; days: number }>('/api/trash/delete', { ids })
    toast.success(`已移到回收站（${res.count} 个），${res.days} 天后自动清理`)
    await load()
  } catch (e: any) {
    toast.error(e.message || '删除失败')
  }
}

async function batchShare(ids: number[]) {
  if (ids.length === 0) return
  try {
    const results: string[] = []
    for (const id of ids) {
      const res = await api.post<{ token: string }>('/api/shares', { file_id: id, days: 7 })
      results.push(`${location.origin}/s/${res.token}`)
    }
    await navigator.clipboard.writeText(results.join('\n'))
    toast.success(`已创建 ${results.length} 个分享链接并复制到剪贴板`)
  } catch (e: any) {
    toast.error(e.message || '创建分享失败')
  }
}

onMounted(async () => {
  await load()
  const q = Number(route.query.preview)
  if (q) {
    const target = files.value.find((f) => f.id === q)
    if (target) await openPreview(target)
  }
})
</script>

<template>
  <div class="container">
    <div class="glass panel">
      <header class="head">
        <h2>我的文件</h2>
        <span class="badge">{{ files.length }}</span>
        <span class="spacer"></span>

        <input v-model="query" class="input search" placeholder="搜索文件名…" @keyup.enter="load" />
        <select v-model="kind" class="input filter" @change="load">
          <option value="">全部类型</option>
          <option value="image">图片</option>
          <option value="video">视频</option>
          <option value="audio">音频</option>
          <option value="doc">文档</option>
        </select>
        <select v-model="sort" class="input filter" @change="load">
          <option value="newest">最新</option>
          <option value="oldest">最旧</option>
          <option value="largest">最大</option>
          <option value="smallest">最小</option>
          <option value="name">名称</option>
        </select>
        <button class="btn btn-sm" :disabled="loading" @click="load">刷新</button>
      </header>

      <div v-if="selected.size > 0" class="bulk">
        <span>已选 {{ selected.size }} 个</span>
        <button class="btn btn-sm" @click="batchShare([...selected])">批量分享</button>
        <button class="btn btn-sm btn-danger" @click="batchDelete([...selected])">移到回收站</button>
      </div>

      <p v-if="loading" class="empty">加载中…</p>
      <p v-else-if="files.length === 0" class="empty">还没有完成的文件</p>

      <template v-else>
        <label class="select-all">
          <input type="checkbox" :checked="selected.size === files.length" @change="toggleAll" />
          全选
        </label>

        <div class="grid">
          <div v-for="f in files" :key="f.id" class="file-card glass-soft" :class="{ picked: selected.has(f.id) }">
            <input class="pick" type="checkbox" :checked="selected.has(f.id)" @change="toggle(f.id)" />

            <div v-if="previewKind(f) === 'image' && f.has_thumbnail" class="thumb">
              <img :src="thumbUrl(f.id)" :alt="f.filename" loading="lazy" />
            </div>
            <div v-else class="file-icon" :data-kind="previewKind(f)">{{ iconOf(f) }}</div>

            <div class="file-main">
              <p class="name" :title="f.filename">{{ f.filename }}</p>
              <p class="muted small">
                {{ formatBytes(f.size) }} · {{ formatDate(f.created_at) }}
              </p>
            </div>

            <div class="file-ops">
              <button class="btn btn-sm" @click="openPreview(f)">预览</button>
              <a class="btn btn-sm" :href="`/api/files/${f.id}/download`">下载</a>
              <button class="btn btn-sm btn-danger" @click="batchDelete([f.id])">删除</button>
            </div>
          </div>
        </div>
      </template>
    </div>

    <!-- 预览弹层 -->
    <div v-if="previewFile" class="preview-mask" @click.self="previewId = null">
      <div class="preview-box glass">
        <header class="preview-head">
          <span class="name">{{ previewFile.filename }}</span>
          <span class="spacer"></span>
          <a class="btn btn-sm" :href="`/api/files/${previewFile.id}/download`">下载</a>
          <button class="btn btn-sm btn-ghost" @click="previewId = null">关闭</button>
        </header>
        <div class="preview-body">
          <img v-if="previewKind(previewFile) === 'image'" :src="previewUrl(previewFile.id)" alt="preview" />
          <video v-else-if="previewKind(previewFile) === 'video'" :src="previewUrl(previewFile.id)" controls></video>
          <audio v-else-if="previewKind(previewFile) === 'audio'" :src="previewUrl(previewFile.id)" controls></audio>
          <iframe v-else-if="previewKind(previewFile) === 'pdf'" :src="previewUrl(previewFile.id)"></iframe>
          <pre v-else-if="previewKind(previewFile) === 'text'" class="text-preview">{{ textContent }}</pre>
          <p v-else class="empty">该类型不支持在线预览，请直接下载</p>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 原生下拉选项配色，避免白底白字 */
select.input option {
  background-color: #1b2140;
  color: #f0f5ff;
}

.panel {
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.head {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.head h2 {
  font-size: var(--font-lg);
  font-weight: 600;
}

.search {
  max-width: 220px;
}

.filter {
  max-width: 120px;
}

/* 批量操作条 */
.bulk {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 10px var(--space-3);
  border-radius: var(--radius-sm);
  background: var(--blue-soft);
  border: 1px solid rgba(37, 99, 235, 0.25);
  font-size: var(--font-sm);
  flex-wrap: wrap;
}

.bulk span {
  margin-right: auto;
}

.select-all {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: var(--font-sm);
  color: var(--color-text-muted);
}

/* 卡片选择框 */
.file-card {
  position: relative;
}

.pick {
  position: absolute;
  top: 10px;
  right: 10px;
  z-index: 2;
  width: 16px;
  height: 16px;
  cursor: pointer;
}

.file-card.picked {
  border-color: var(--color-primary);
  background: var(--blue-soft);
}

/* 图片缩略图 */
.thumb {
  width: 40px;
  height: 40px;
  border-radius: var(--radius-sm);
  overflow: hidden;
  flex-shrink: 0;
  background: var(--panel-muted);
}

.thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: var(--space-3);
}

.file-card {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3);
}

.file-icon {
  font-size: 22px;
  width: 40px;
  height: 40px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-sm);
  background: rgba(255, 255, 255, 0.12);
}

.file-main {
  flex: 1;
  min-width: 0;
}

.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.small {
  font-size: var(--font-xs);
}

.tag {
  margin-left: 6px;
  padding: 0 6px;
  border-radius: 4px;
  background: rgba(16, 185, 129, 0.12);
  color: var(--color-success);
}

.file-ops {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.preview-mask {
  position: fixed;
  inset: 0;
  background: rgba(15, 23, 42, 0.55);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 120;
  padding: var(--space-4);
}

.preview-box {
  width: min(1000px, 94vw);
  height: min(80vh, 800px);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.preview-head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--glass-border);
}

.preview-body {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: auto;
  background: var(--panel-muted);
}

.preview-body img,
.preview-body video {
  max-width: 100%;
  max-height: 100%;
}

.preview-body audio {
  width: 80%;
}

.preview-body iframe {
  width: 100%;
  height: 100%;
  border: none;
}

.text-preview {
  width: 100%;
  height: 100%;
  margin: 0;
  padding: var(--space-4);
  overflow: auto;
  font-family: ui-monospace, Menlo, monospace;
  font-size: var(--font-xs);
  color: var(--color-text);
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
