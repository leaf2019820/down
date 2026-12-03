<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { useUserStore } from '@/stores/user'
import { useTaskStore } from '@/stores/tasks'
import TaskComposer from '@/components/TaskComposer.vue'
import TaskCard from '@/components/TaskCard.vue'

const user = useUserStore()
const store = useTaskStore()

let timer: number | undefined

onMounted(async () => {
  await store.refresh()
  // SSE 推送进度，同时低频拉取保证状态一致
  timer = window.setInterval(() => store.refresh(), 8000)
})

onUnmounted(() => {
  if (timer) window.clearInterval(timer)
})
</script>

<template>
  <div class="container home">
    <header class="hero">
      <h1>离线下载</h1>
      <p>粘贴链接，服务器替你下载，完成后随时取回。</p>
    </header>

    <TaskComposer />

    <div class="row panels">
      <section class="glass panel">
        <header class="panel-head">
          <h3>进行中</h3>
          <span class="badge">{{ store.active.length }}</span>
        </header>
        <div class="list">
          <p v-if="store.active.length === 0" class="empty">
            当前暂无下载任务
          </p>
          <TaskCard v-for="t in store.active" :key="t.id" :task="t" />
        </div>
      </section>

      <section class="glass panel">
        <header class="panel-head">
          <h3>最近完成</h3>
          <span class="badge">{{ store.finished.length }}</span>
        </header>
        <div class="list">
          <p v-if="store.finished.length === 0" class="empty">
            还没有下载记录
          </p>
          <TaskCard v-for="t in store.finished.slice(0, 30)" :key="t.id" :task="t" />
        </div>
      </section>
    </div>

    <p v-if="!user.isLoggedIn" class="hint muted">
      当前为匿名模式，下载的文件 24 小时后自动清理。
      <router-link to="/login">登录</router-link> 后可长期保存与管理。
    </p>
  </div>
</template>

<style scoped>
.home {
  padding: var(--space-5) 0 var(--space-6);
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

/* 标题区：压在照片上，给文字一块局部底衬（不是全屏遮罩） */
.hero {
  align-self: flex-start;
  margin-bottom: var(--space-1);
  padding: 10px 18px 11px 16px;
  border-radius: var(--radius-md);
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  backdrop-filter: blur(16px) saturate(1.1);
  -webkit-backdrop-filter: blur(16px) saturate(1.1);
  box-shadow: var(--glass-shadow);
}

.hero h1 {
  font-size: var(--font-xl);
  font-weight: 600;
  letter-spacing: -0.4px;
  margin-bottom: 4px;
  text-shadow: none;
}

.hero p {
  font-size: var(--font-sm);
  color: var(--color-text-muted);
  text-shadow: none;
}

.panels {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: var(--space-4);
  align-items: start;
}

.panel {
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.panel-head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.panel-head h3 {
  font-size: var(--font-sm);
  font-weight: 600;
  letter-spacing: 0.6px;
  text-transform: uppercase;
  color: var(--color-text-muted);
}

.list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.empty {
  padding: var(--space-5) 0;
  text-align: center;
  font-size: var(--font-sm);
  color: var(--color-text-muted);
  opacity: 0.75;
}

.hint {
  align-self: center;
  font-size: var(--font-xs);
  text-align: center;
  color: var(--color-text-muted);
  padding: 7px 16px;
  border-radius: 999px;
  background: var(--glass-bg-strong);
  border: 1px solid var(--line);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
}

.hint a {
  color: var(--color-primary);
}
</style>
