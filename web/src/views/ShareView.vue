<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '@/api/client'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

interface ShareInfo {
  filename: string
  size: number
  content_type: string
  expires_at: string | null
  has_password: boolean
}

const route = useRoute()
const token = route.params.token as string
const info = ref<ShareInfo | null>(null)
const error = ref('')
const password = ref('')
const needPassword = ref(false)
const loading = ref(true)

async function load() {
  try {
    info.value = await api.get<ShareInfo>(`/api/shares/public/${token}`)
    needPassword.value = info.value.has_password
  } catch (e: any) {
    error.value = e.message || '分享链接不存在或已失效'
  } finally {
    loading.value = false
  }
}

function download() {
  const base = `/api/shares/public/${token}/download`
  const url = password.value ? `${base}?password=${encodeURIComponent(password.value)}` : base
  window.location.href = url
  toast.success('开始下载')
}

onMounted(load)
</script>

<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>文件分享</h2>

      <p v-if="loading" class="muted">加载中…</p>
      <p v-else-if="error" class="err">{{ error }}</p>

      <template v-else-if="info">
        <div class="info">
          <p class="name">{{ info.filename }}</p>
          <p class="muted small">
            {{ formatBytes(info.size) }} ·
            {{ info.expires_at ? '过期时间 ' + formatDate(info.expires_at) : '永久有效' }}
          </p>
        </div>

        <div v-if="needPassword" class="field">
          <label>访问密码</label>
          <input v-model="password" class="input" type="password" placeholder="请输入访问密码" />
        </div>

        <button class="btn btn-primary full" @click="download">下载文件</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.narrow {
  max-width: 480px;
}

.card {
  padding: var(--space-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.card h2 {
  font-size: var(--font-lg);
}

.info .name {
  font-size: var(--font-md);
  font-weight: 600;
  word-break: break-all;
}

.small {
  font-size: var(--font-xs);
}

.full {
  width: 100%;
}

.err {
  color: var(--color-danger);
}
</style>
