<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { ShareItem, TaskItem, ScheduledItem } from '@/types'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

const tab = ref<'shares' | 'scheduled'>('shares')

const shares = ref<ShareItem[]>([])
const tasks = ref<TaskItem[]>([])
const scheduled = ref<ScheduledItem[]>([])

const selectedFile = ref<number | null>(null)
const expiresHours = ref(24)
const maxDownloads = ref(0)
const password = ref('')
const creating = ref(false)

const newName = ref('')
const newUrl = ref('')
const newCron = ref('0 3 * * *')

const completedFiles = computed(() => tasks.value.filter((t) => t.status === 'completed' && t.file_id))

async function loadShares() {
  try {
    shares.value = await api.get<ShareItem[]>('/api/shares')
  } catch (e: any) {
    toast.error(e.message || '加载分享失败')
  }
}

async function loadFiles() {
  try {
    tasks.value = await api.get<TaskItem[]>('/api/history')
  } catch {
    /* 忽略 */
  }
}

async function loadScheduled() {
  try {
    scheduled.value = await api.get<ScheduledItem[]>('/api/scheduled')
  } catch (e: any) {
    toast.error(e.message || '加载定时任务失败')
  }
}

async function createShare() {
  if (!selectedFile.value) {
    toast.warning('请先选择文件')
    return
  }
  creating.value = true
  try {
    const res = await api.post<{ url: string }>('/api/shares', {
      file_id: selectedFile.value,
      expires_hours: expiresHours.value,
      max_downloads: maxDownloads.value,
      password: password.value
    })
    await navigator.clipboard?.writeText(location.origin + res.url).catch(() => undefined)
    toast.success('分享已创建，链接已复制')
    password.value = ''
    await loadShares()
  } catch (e: any) {
    toast.error(e.message || '创建失败')
  } finally {
    creating.value = false
  }
}

async function removeShare(id: number) {
  try {
    await api.del(`/api/shares/${id}`)
    toast.success('已删除')
    await loadShares()
  } catch (e: any) {
    toast.error(e.message || '删除失败')
  }
}

async function createScheduled() {
  if (!newUrl.value.trim()) {
    toast.warning('请输入下载链接')
    return
  }
  try {
    await api.post('/api/scheduled', {
      name: newName.value || '定时下载',
      url: newUrl.value.trim(),
      cron: newCron.value
    })
    toast.success('已创建')
    newName.value = ''
    newUrl.value = ''
    await loadScheduled()
  } catch (e: any) {
    toast.error(e.message || '创建失败')
  }
}

async function toggleScheduled(item: ScheduledItem) {
  try {
    await api.patch(`/api/scheduled/${item.ID}`, { enabled: !item.Enabled })
    await loadScheduled()
  } catch (e: any) {
    toast.error(e.message || '操作失败')
  }
}

async function removeScheduled(id: number) {
  try {
    await api.del(`/api/scheduled/${id}`)
    await loadScheduled()
  } catch (e: any) {
    toast.error(e.message || '删除失败')
  }
}

function copyLink(url: string) {
  navigator.clipboard?.writeText(location.origin + url)
  toast.success('链接已复制')
}

onMounted(async () => {
  await Promise.all([loadShares(), loadFiles(), loadScheduled()])
})
</script>

<template>
  <div class="container">
    <div class="tabs glass">
      <button :class="{ active: tab === 'shares' }" @click="tab = 'shares'">分享链接</button>
      <button :class="{ active: tab === 'scheduled' }" @click="tab = 'scheduled'">定时任务</button>
    </div>

    <!-- 分享 -->
    <section v-if="tab === 'shares'" class="glass panel">
      <div class="create-row">
        <select v-model="selectedFile" class="input">
          <option :value="null">选择要分享的文件…</option>
          <option v-for="f in completedFiles" :key="f.id" :value="f.file_id">
            {{ f.filename }} ({{ formatBytes(f.size) }})
          </option>
        </select>
        <input v-model.number="expiresHours" class="input narrow-input" type="number" min="0" placeholder="有效小时" title="0 表示永久" />
        <input v-model.number="maxDownloads" class="input narrow-input" type="number" min="0" placeholder="次数上限" title="0 表示不限" />
        <input v-model="password" class="input narrow-input" placeholder="访问密码（可选）" />
        <button class="btn btn-primary" :disabled="creating" @click="createShare">创建分享</button>
      </div>

      <p v-if="shares.length === 0" class="empty">还没有创建分享</p>
      <div v-else class="list">
        <div v-for="s in shares" :key="s.id" class="share-item glass-soft">
          <div class="main">
            <p class="name">{{ s.filename }} <span class="muted small">{{ formatBytes(s.size) }}</span></p>
            <p class="muted small">
              {{ s.download_count }} 次下载 · 过期：{{ s.expires_at ? formatDate(s.expires_at) : '永久' }}
              <span v-if="s.has_password" class="lock">🔒 有密码</span>
            </p>
          </div>
          <div class="ops">
            <button class="btn btn-sm" @click="copyLink(s.url)">复制链接</button>
            <a class="btn btn-sm" :href="s.url" target="_blank">打开</a>
            <button class="btn btn-sm btn-danger" @click="removeShare(s.id)">删除</button>
          </div>
        </div>
      </div>
    </section>

    <!-- 定时任务 -->
    <section v-else class="glass panel">
      <div class="create-row">
        <input v-model="newName" class="input narrow-input" placeholder="名称" />
        <input v-model="newUrl" class="input" placeholder="下载链接" />
        <input v-model="newCron" class="input narrow-input" placeholder="0 3 * * *" title="分 时 日 月 周" />
        <button class="btn btn-primary" @click="createScheduled">添加</button>
      </div>
      <p class="muted small">cron 为 5 段格式，例如 <code>0 3 * * *</code> 表示每天 3 点。</p>

      <p v-if="scheduled.length === 0" class="empty">还没有定时任务</p>
      <div v-else class="list">
        <div v-for="s in scheduled" :key="s.ID" class="share-item glass-soft">
          <div class="main">
            <p class="name">
              {{ s.Name }}
              <span class="badge" :class="s.Enabled ? 'completed' : 'paused'">{{ s.Enabled ? '启用' : '暂停' }}</span>
            </p>
            <p class="muted small">{{ s.Cron }} · 已执行 {{ s.RunCount }} 次</p>
            <p v-if="s.LastError" class="muted small err">{{ s.LastError }}</p>
          </div>
          <div class="ops">
            <button class="btn btn-sm" @click="toggleScheduled(s)">{{ s.Enabled ? '暂停' : '启用' }}</button>
            <button class="btn btn-sm btn-danger" @click="removeScheduled(s.ID)">删除</button>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
/* 原生下拉选项配色，避免白底白字 */
select.input option {
  background-color: #1b2140;
  color: #f0f5ff;
}

.tabs {
  display: flex;
  gap: var(--space-2);
  padding: 6px;
  margin-bottom: var(--space-4);
  border-radius: var(--radius-md);
}

.tabs button {
  flex: 1;
  padding: 10px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  font-family: inherit;
  font-size: var(--font-sm);
  cursor: pointer;
  transition: all 0.2s ease;
}

.tabs button.active {
  background: var(--panel-muted);
  color: var(--color-text);
}

.panel {
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.create-row {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.create-row .input {
  flex: 1;
  min-width: 140px;
}

.narrow-input {
  max-width: 170px;
}

.list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.share-item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3);
  flex-wrap: wrap;
}

.main {
  flex: 1;
  min-width: 200px;
}

.name {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.small {
  font-size: var(--font-xs);
}

.err {
  color: var(--color-danger);
}

.lock {
  margin-left: 8px;
}

.ops {
  display: flex;
  gap: 6px;
}
</style>
