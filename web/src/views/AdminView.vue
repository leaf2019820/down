<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { api } from '@/api/client'
import type { AdminOverview, AdminUser, SettingItem } from '@/types'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

const tab = ref<'overview' | 'storage' | 'settings' | 'verify' | 'users'>('overview')

const overview = ref<AdminOverview | null>(null)
const settings = ref<SettingItem[]>([])
const users = ref<AdminUser[]>([])
const storageName = ref('')
const storageErr = ref('')
const draft = ref<Record<string, string>>({})
const saving = ref(false)
const testing = ref(false)

// 存储相关设置分组
const storageKeys = ['storage_provider', 's3_endpoint', 's3_region', 's3_bucket', 's3_access_key', 's3_secret_key', 's3_use_ssl', 's3_path_style']
const otherGroups: { title: string; keys: string[] }[] = [
  { title: '下载与队列', keys: ['max_concurrent_downloads', 'max_global_downloads', 'max_file_size_mb', 'queue_enabled'] },
  { title: '存储与清理', keys: ['file_retention_hours', 'cleanup_interval_minutes', 'default_storage_quota_mb'] },
  { title: '站点', keys: ['allow_registration', 'allow_password_reset'] },
  { title: '服务器定位', keys: ['amap_api_key'] },
  { title: '下载增强', keys: ['segment_count', 'max_speed_mbps'] },
  { title: '回收站与团队', keys: ['trash_retention_days', 'max_team_members'] }
]

// 验证码服务
const verifyKeys = [
  'verifymail_url',
  'verifymail_key',
  'verify_required_register',
  'verify_required_login'
]

const verifySettings = computed(() =>
  verifyKeys.filter((k) => byKey.value[k]).map((k) => byKey.value[k])
)

const byKey = computed(() => {
  const map: Record<string, SettingItem> = {}
  for (const s of settings.value) map[s.key] = s
  return map
})

const storageSettings = computed(() => storageKeys.filter((k) => byKey.value[k]).map((k) => byKey.value[k]))

function label(key: string): string {
  return byKey.value[key]?.description || key
}

function setVal(key: string, value: string) {
  draft.value[key] = value
}

function getVal(key: string): string {
  if (key in draft.value) return draft.value[key]
  return byKey.value[key]?.value ?? ''
}

async function loadAll() {
  try {
    overview.value = await api.get<AdminOverview>('/api/admin/overview')
    const data = await api.get<{ settings: SettingItem[]; storage: string; storage_err: string }>('/api/admin/settings')
    settings.value = data.settings
    storageName.value = data.storage
    storageErr.value = data.storage_err
    draft.value = {}
  } catch (e: any) {
    toast.error(e.message || '加载失败')
  }
}

async function loadUsers() {
  try {
    users.value = await api.get<AdminUser[]>('/api/admin/users')
  } catch (e: any) {
    toast.error(e.message || '加载用户失败')
  }
}

async function save() {
  if (Object.keys(draft.value).length === 0) {
    toast.warning('没有修改')
    return
  }
  saving.value = true
  try {
    const res = await api.put<{ updated: number; storage: string }>('/api/admin/settings', {
      settings: draft.value
    })
    toast.success(`已保存 ${res.updated} 项，当前存储: ${res.storage}`)
    await loadAll()
  } catch (e: any) {
    toast.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function testStorage() {
  testing.value = true
  try {
    const res = await api.post<{ ok: boolean; error?: string; provider: string }>('/api/admin/storage/test')
    if (res.ok) {
      toast.success(`存储后端可用: ${res.provider}`)
    } else {
      toast.error(`存储不可用: ${res.error}`)
    }
  } catch (e: any) {
    toast.error(e.message || '测试失败')
  } finally {
    testing.value = false
  }
}

async function runCleanup() {
  try {
    const res = await api.post<{ removed: number }>('/api/admin/cleanup')
    toast.success(`已清理 ${res.removed} 个过期文件`)
    await loadAll()
  } catch (e: any) {
    toast.error(e.message || '清理失败')
  }
}

async function toggleAdmin(u: AdminUser) {
  try {
    await api.patch(`/api/admin/users/${u.id}`, { is_admin: !u.is_admin })
    await loadUsers()
  } catch (e: any) {
    toast.error(e.message || '操作失败')
  }
}

async function toggleActive(u: AdminUser) {
  try {
    await api.patch(`/api/admin/users/${u.id}`, { is_active: !u.is_active })
    await loadUsers()
  } catch (e: any) {
    toast.error(e.message || '操作失败')
  }
}

async function setQuota(u: AdminUser) {
  const input = prompt('设置存储配额（MB，0 表示不限）', String(u.storage_quota || 0))
  if (input === null) return
  const value = Number(input)
  if (Number.isNaN(value) || value < 0) {
    toast.error('请输入有效数字')
    return
  }
  try {
    await api.patch(`/api/admin/users/${u.id}`, { storage_quota: value })
    toast.success('已更新配额')
    await loadUsers()
  } catch (e: any) {
    toast.error(e.message || '操作失败')
  }
}

onMounted(async () => {
  await loadAll()
  await loadUsers()
})
</script>

<template>
  <div class="container">
    <div class="tabs glass">
      <button :class="{ active: tab === 'overview' }" @click="tab = 'overview'">概览</button>
      <button :class="{ active: tab === 'storage' }" @click="tab = 'storage'">存储后端</button>
      <button :class="{ active: tab === 'settings' }" @click="tab = 'settings'">系统设置</button>
          <button :class="{ active: tab === 'verify' }" @click="tab = 'verify'">验证码服务</button>
      <button :class="{ active: tab === 'users' }" @click="tab = 'users'">用户管理</button>
    </div>

    <!-- 概览 -->
    <section v-if="tab === 'overview'" class="glass panel">
      <h2>概览</h2>
      <div v-if="overview" class="stats">
        <div class="stat glass-soft"><span class="k">用户</span><span class="v">{{ overview.users }}</span></div>
        <div class="stat glass-soft"><span class="k">文件</span><span class="v">{{ overview.files }}</span></div>
        <div class="stat glass-soft"><span class="k">任务</span><span class="v">{{ overview.tasks }}</span></div>
        <div class="stat glass-soft"><span class="k">分享</span><span class="v">{{ overview.shares }}</span></div>
        <div class="stat glass-soft"><span class="k">定时任务</span><span class="v">{{ overview.scheduled }}</span></div>
        <div class="stat glass-soft"><span class="k">占用空间</span><span class="v">{{ formatBytes(overview.storage_bytes) }}</span></div>
      </div>

      <div class="row-actions">
        <button class="btn" @click="runCleanup">立即清理过期文件</button>
        <button class="btn" :disabled="testing" @click="testStorage">{{ testing ? '测试中…' : '测试存储后端' }}</button>
      </div>
    </section>

    <!-- 存储后端 -->
    <section v-else-if="tab === 'storage'" class="glass panel">
      <h2>存储后端</h2>
      <p class="muted small">
        当前生效：<b>{{ storageName }}</b>
        <span v-if="storageErr" class="err">（{{ storageErr }}）</span>
      </p>

      <div class="grid">
        <div v-for="s in storageSettings" :key="s.key" class="field">
          <label>{{ label(s.key) }}<span class="key">{{ s.key }}</span></label>
          <select
            v-if="s.key === 'storage_provider' || s.key === 's3_use_ssl' || s.key === 's3_path_style'"
            class="input"
            :value="getVal(s.key)"
            @change="setVal(s.key, ($event.target as HTMLSelectElement).value)"
          >
            <template v-if="s.key === 'storage_provider'">
              <option value="local">本地磁盘</option>
              <option value="s3">S3 兼容（OSS / MinIO / AWS）</option>
            </template>
            <template v-else>
              <option value="true">是</option>
              <option value="false">否</option>
            </template>
          </select>
          <input
            v-else
            class="input"
            :type="s.secret ? 'password' : 'text'"
            :value="getVal(s.key)"
            :placeholder="s.secret && s.is_set ? '已设置（留空则不修改）' : ''"
            @input="setVal(s.key, ($event.target as HTMLInputElement).value)"
          />
        </div>
      </div>

      <p class="muted small">
        阿里云 OSS 示例：endpoint 填 <code>oss-cn-hangzhou.aliyuncs.com</code>，
        region 填 <code>oss-cn-hangzhou</code>，Path-Style 选“否”。
        MinIO 一般 Path-Style 选“是”。
      </p>

      <div class="row-actions">
        <button class="btn btn-primary" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存并生效' }}</button>
        <button class="btn" :disabled="testing" @click="testStorage">{{ testing ? '测试中…' : '测试连接' }}</button>
      </div>
    </section>

    <!-- 系统设置 -->
    <section v-else-if="tab === 'settings'" class="glass panel">
      <h2>系统设置</h2>
      <div v-for="group in otherGroups" :key="group.title" class="group">
        <h4>{{ group.title }}</h4>
        <div class="grid">
          <div v-for="key in group.keys" :key="key" class="field">
            <label>{{ label(key) }}<span class="key">{{ key }}</span></label>
            <select
              v-if="['queue_enabled', 'allow_registration'].includes(key)"
              class="input"
              :value="getVal(key)"
              @change="setVal(key, ($event.target as HTMLSelectElement).value)"
            >
              <option value="true">开启</option>
              <option value="false">关闭</option>
            </select>
            <input
              v-else
              class="input"
              type="number"
              min="0"
              :value="getVal(key)"
              @input="setVal(key, ($event.target as HTMLInputElement).value)"
            />
          </div>
        </div>
      </div>

      <div class="row-actions">
        <button class="btn btn-primary" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存设置' }}</button>
      </div>
    </section>

    <!-- 验证码服务 -->
    <section v-if="tab === 'verify'" class="glass panel">
      <h2>验证码服务</h2>
      <p class="muted small">
        接入独立的验证码邮件系统，用于注册、登录、找回密码、变更邮箱。
        在邮件系统的「模板管理」中创建应用，把 API Key 填到这里。
      </p>

      <div v-for="s in verifySettings" :key="s.key" class="field">
        <label>{{ s.description }} <code class="key">{{ s.key }}</code></label>
        <select
          v-if="['verify_required_register', 'verify_required_login'].includes(s.key)"
          class="input"
          :value="getVal(s.key)"
          @change="setVal(s.key, ($event.target as HTMLSelectElement).value)"
        >
          <option value="true">开启</option>
          <option value="false">关闭</option>
        </select>
        <input
          v-else
          class="input"
          :type="s.key === 'verifymail_key' ? 'password' : 'text'"
          :value="getVal(s.key)"
          :placeholder="s.key === 'verifymail_url' ? 'https://mail.rxleaf.cn' : s.key === 'verifymail_key' ? 'ak_xxxxxxxx' : ''"
          @input="setVal(s.key, ($event.target as HTMLInputElement).value)"
        />
      </div>

      <div class="tips glass-soft">
        <p class="small">接口：<code>POST /api/verify/send</code> 与 <code>POST /api/verify/check</code></p>
        <p class="small">场景：register（注册）· login（登录）· reset（找回密码）· change（变更邮箱）</p>
        <p class="small">未配置时注册与找回密码不可用，已有账号仍可用密码登录。</p>
      </div>

      <div class="row">
        <button class="btn btn-primary" :disabled="saving" @click="save">保存设置</button>
      </div>
    </section>

    <!-- 用户 -->
    <section v-else class="glass panel">
      <h2>用户管理</h2>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>邮箱</th>
              <th>用户名</th>
              <th>角色</th>
              <th>状态</th>
              <th>已用/配额</th>
              <th>任务</th>
              <th>注册时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in users" :key="u.id">
              <td>{{ u.id }}</td>
              <td class="ellipsis" :title="u.email">{{ u.email }}</td>
              <td>{{ u.username }}</td>
              <td><span class="badge" :class="u.is_admin ? 'downloading' : ''">{{ u.is_admin ? '管理员' : '普通用户' }}</span></td>
              <td><span class="badge" :class="u.is_active ? 'completed' : 'failed'">{{ u.is_active ? '正常' : '禁用' }}</span></td>
              <td>{{ formatBytes(u.storage_used) }} / {{ u.storage_quota ? u.storage_quota + 'MB' : '不限' }}</td>
              <td>{{ u.task_count }}</td>
              <td class="muted small">{{ formatDate(u.created_at) }}</td>
              <td class="ops">
                <button class="btn btn-sm" @click="toggleAdmin(u)">{{ u.is_admin ? '取消管理员' : '设为管理员' }}</button>
                <button class="btn btn-sm" @click="toggleActive(u)">{{ u.is_active ? '禁用' : '启用' }}</button>
                <button class="btn btn-sm" @click="setQuota(u)">配额</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style scoped>
.tips {
  padding: var(--space-3);
  display: flex;
  flex-direction: column;
  gap: 4px;
  border-radius: var(--radius-sm);
}
.tips code {
  font-family: ui-monospace, Menlo, monospace;
  font-size: 11px;
  background: var(--panel-muted);
  padding: 1px 5px;
  border-radius: 4px;
}
.small {
  font-size: var(--font-xs);
  color: var(--color-text-muted);
}
.row {
  display: flex;
  gap: var(--space-2);
  margin-top: var(--space-3);
  flex-wrap: wrap;
}

/* 原生下拉选项配色（scoped 下需显式声明，避免白底白字） */
select.input option {
  background-color: #1b2140;
  color: #f0f5ff;
}

select.input option:checked {
  background-color: #2c3a6b;
  color: #ffffff;
}

.tabs {
  display: flex;
  gap: var(--space-2);
  padding: 6px;
  margin-bottom: var(--space-4);
  border-radius: var(--radius-md);
  flex-wrap: wrap;
}

.tabs button {
  flex: 1;
  min-width: 100px;
  padding: 9px 14px;
  border: 1px solid transparent;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-muted);
  font-family: inherit;
  font-size: var(--font-sm);
  letter-spacing: 0.3px;
  cursor: pointer;
  transition: color 0.18s ease, background 0.18s ease, border-color 0.18s ease;
}

.tabs button:hover {
  color: var(--color-text);
  background: var(--blue-soft);
}

.tabs button.active {
  background: var(--color-primary-soft);
  border-color: var(--blue);
  color: var(--color-primary);
  font-weight: 500;
}

.panel {
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.panel h2 {
  font-size: var(--font-lg);
}

.stats {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: var(--space-3);
}

.stat {
  padding: var(--space-3);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.stat .k {
  font-size: var(--font-xs);
  color: var(--color-text-muted);
}

.stat .v {
  font-size: var(--font-lg);
  font-weight: 600;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.field label {
  display: flex;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 6px;
  /* 长标题换行时预留两行，保证同排输入框顶部对齐 */
  min-height: 2.6em;
  line-height: 1.3;
}

.key {
  font-family: ui-monospace, 'SFMono-Regular', Menlo, monospace;
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--panel-muted);
  color: var(--color-text-faint);
  font-weight: 400;
  letter-spacing: 0;
}

.group {
  border-top: 1px solid var(--line);
  padding-top: var(--space-4);
}

.group h4 {
  margin-bottom: var(--space-3);
  color: var(--color-primary);
  font-size: var(--font-xs);
  font-weight: 600;
  letter-spacing: 1.2px;
  text-transform: uppercase;
}

.row-actions {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  margin-top: var(--space-2);
}

.err {
  color: var(--color-danger);
}

.table-wrap {
  overflow-x: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--font-sm);
}

th,
td {
  padding: 10px 12px;
  text-align: left;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}

th {
  color: var(--color-text-muted);
  font-weight: 500;
}

.ellipsis {
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ops {
  display: flex;
  gap: 6px;
}
</style>
