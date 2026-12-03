<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { TeamItem, TeamMemberItem } from '@/types'
import { toast } from '@/utils/toast'
import { formatDate } from '@/utils/format'

const teams = ref<TeamItem[]>([])
const members = ref<TeamMemberItem[]>([])
const activeTeam = ref<number | null>(null)

const newName = ref('')
const newDesc = ref('')
const inviteEmail = ref('')

async function load() {
  try {
    teams.value = await api.get<TeamItem[]>('/api/teams')
  } catch (e: any) {
    toast.error(e.message || '加载失败')
  }
}

async function createTeam() {
  if (!newName.value.trim()) {
    toast.warning('请输入团队名称')
    return
  }
  try {
    await api.post('/api/teams', { name: newName.value.trim(), description: newDesc.value })
    newName.value = ''
    newDesc.value = ''
    toast.success('团队已创建')
    await load()
  } catch (e: any) {
    toast.error(e.message || '创建失败')
  }
}

async function openMembers(id: number) {
  activeTeam.value = id
  try {
    members.value = await api.get<TeamMemberItem[]>(`/api/teams/${id}/members`)
  } catch (e: any) {
    toast.error(e.message || '加载成员失败')
  }
}

async function invite() {
  if (!activeTeam.value || !inviteEmail.value.trim()) return
  try {
    await api.post(`/api/teams/${activeTeam.value}/members`, { email: inviteEmail.value.trim() })
    inviteEmail.value = ''
    toast.success('已添加成员')
    await openMembers(activeTeam.value)
    await load()
  } catch (e: any) {
    toast.error(e.message || '添加失败')
  }
}

async function removeMember(userId: number) {
  if (!activeTeam.value) return
  try {
    await api.del(`/api/teams/${activeTeam.value}/members/${userId}`)
    toast.success('已移除')
    await openMembers(activeTeam.value)
    await load()
  } catch (e: any) {
    toast.error(e.message || '操作失败')
  }
}

async function removeTeam(id: number) {
  if (!confirm('确定删除该团队？团队文件会回到个人空间')) return
  try {
    await api.del(`/api/teams/${id}`)
    toast.success('已删除')
    if (activeTeam.value === id) {
      activeTeam.value = null
      members.value = []
    }
    await load()
  } catch (e: any) {
    toast.error(e.message || '删除失败')
  }
}

onMounted(load)
</script>

<template>
  <div class="container">
    <div class="glass panel">
      <h2>团队空间</h2>
      <p class="muted small">团队成员可以共享同一个文件空间</p>

      <div class="create-row">
        <input v-model="newName" class="input" placeholder="团队名称" />
        <input v-model="newDesc" class="input" placeholder="描述（可选）" />
        <button class="btn btn-primary" @click="createTeam">创建团队</button>
      </div>

      <p v-if="teams.length === 0" class="empty">还没有加入任何团队</p>
      <div v-else class="list">
        <div v-for="t in teams" :key="t.id" class="team-card glass-soft">
          <div class="main">
            <p class="name">
              {{ t.name }}
              <span class="badge">{{ t.role === 'owner' ? '创建者' : '成员' }}</span>
            </p>
            <p class="muted small">
              {{ t.member_count }} 人 · {{ t.file_count }} 个文件 · {{ formatDate(t.created_at) }}
            </p>
          </div>
          <div class="ops">
            <button class="btn btn-sm" @click="openMembers(t.id)">成员</button>
            <button v-if="t.role === 'owner'" class="btn btn-sm btn-danger" @click="removeTeam(t.id)">删除</button>
          </div>
        </div>
      </div>

      <div v-if="activeTeam" class="members">
        <h4>成员管理</h4>
        <div class="create-row">
          <input v-model="inviteEmail" class="input" placeholder="成员邮箱" />
          <button class="btn btn-primary" @click="invite">添加成员</button>
        </div>
        <div v-for="m in members" :key="m.user_id" class="member-row">
          <span>{{ m.username }} <em class="muted small">{{ m.email }}</em></span>
          <span class="badge">{{ m.role === 'owner' ? '创建者' : '成员' }}</span>
          <button v-if="m.role !== 'owner'" class="btn btn-sm btn-danger" @click="removeMember(m.user_id)">移除</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.panel { padding: var(--space-4); display: flex; flex-direction: column; gap: var(--space-3); }
.panel h2 { font-size: var(--font-lg); }
.small { font-size: var(--font-xs); }
.create-row { display: flex; gap: var(--space-2); flex-wrap: wrap; }
.create-row .input { flex: 1; min-width: 160px; }
.list { display: flex; flex-direction: column; gap: var(--space-2); }
.team-card { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3); flex-wrap: wrap; }
.main { flex: 1; min-width: 200px; }
.name { display: flex; align-items: center; gap: var(--space-2); }
.ops { display: flex; gap: 6px; }
.members { border-top: 1px solid var(--glass-border); padding-top: var(--space-3); display: flex; flex-direction: column; gap: var(--space-2); }
.members h4 { color: var(--color-primary); font-size: var(--font-sm); }
.member-row { display: flex; align-items: center; gap: var(--space-3); padding: 8px 0; border-bottom: 1px solid rgba(255,255,255,.08); }
.member-row span:first-child { flex: 1; }
</style>
