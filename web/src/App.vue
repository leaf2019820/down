<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useUserStore } from '@/stores/user'
import { api, monitorApi } from '@/api/client'
import type { SystemStatus, VisitorLocation } from '@/types'
import AppHeader from '@/components/AppHeader.vue'
import StatusBar from '@/components/StatusBar.vue'
import ToastHost from '@/components/ToastHost.vue'
import { useThemeStore } from '@/stores/theme'

const user = useUserStore()
const theme = useThemeStore()
const status = ref<SystemStatus | null>(null)
const visitor = ref<VisitorLocation | null>(null)

theme.init()

onMounted(async () => {
  if (!user.loaded) {
    await user.fetchMe()
  }
  const poll = async () => {
    try {
      status.value = await api.get<SystemStatus>('/api/monitor/system')
    } catch {
      status.value = null
    }
  }
  await poll()
  setInterval(poll, 5000)

  // 访客位置只需查一次（后端按 IP 缓存 12 小时）
  try {
    visitor.value = await monitorApi.visitorLocation()
  } catch {
    visitor.value = null
  }
})
</script>

<template>
  <div class="app-shell">
    <AppHeader />
    <main class="main">
      <router-view v-slot="{ Component }">
        <transition name="page" mode="out-in">
          <component :is="Component" />
        </transition>
      </router-view>
    </main>
    <StatusBar :status="status" :visitor="visitor" />
    <ToastHost />
  </div>
</template>

<style scoped>
.app-shell {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
}

.main {
  flex: 1;
  padding: var(--space-5) 0 var(--space-6);
}

/* 内容不足一屏时把状态栏推到底部 */
.app-shell > footer {
  margin-top: auto;
}

.page-enter-active,
.page-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.page-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.page-leave-to {
  opacity: 0;
}
</style>
