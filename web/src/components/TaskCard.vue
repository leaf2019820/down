<script setup lang="ts">
import { computed } from 'vue'
import type { TaskItem } from '@/types'
import { formatBytes, statusText } from '@/utils/format'
import { useTaskStore } from '@/stores/tasks'

const props = defineProps<{ task: TaskItem }>()
const store = useTaskStore()

const active = computed(() =>
  ['queued', 'downloading', 'paused', 'processing'].includes(props.task.status)
)

const percent = computed(() => {
  if (props.task.status === 'completed') return 100
  return Math.min(100, Math.max(0, props.task.progress || 0))
})

const canPause = computed(() => ['queued', 'downloading'].includes(props.task.status))
const canResume = computed(() => props.task.status === 'paused')
const canRetry = computed(() => ['failed', 'cancelled'].includes(props.task.status))
</script>

<template>
  <div class="task fade-up" :data-status="statusText(task.status)">
    <div class="head">
      <span class="name" :title="task.filename">{{ task.filename }}</span>
      <span class="badge" :class="task.status">{{ statusText(task.status) }}</span>
    </div>

    <div v-if="active" class="bar">
      <div class="progress-track">
        <div class="progress-fill" :style="{ width: percent + '%' }"></div>
      </div>
      <div class="meta">
        <span>{{ percent }}%</span>
        <span>{{ formatBytes(task.size) }}</span>
      </div>
    </div>

    <p v-else-if="task.status === 'failed' && task.error" class="error">{{ task.error }}</p>

    <div class="ops">
      <button v-if="canPause" class="btn btn-sm" @click="store.pause(task.id)">暂停</button>
      <button v-if="canResume" class="btn btn-sm" @click="store.resume(task.id)">继续</button>
      <button v-if="canRetry" class="btn btn-sm" @click="store.retry(task.id)">重试</button>
      <router-link
        v-if="task.status === 'completed' && task.file_id"
        :to="'/files?preview=' + task.file_id"
        class="btn btn-sm"
      >预览</router-link>
      <a
        v-if="task.status === 'completed' && task.file_id"
        class="btn btn-sm"
        :href="'/api/files/' + task.file_id + '/download'"
      >下载</a>
      <span class="spacer"></span>
      <button v-if="active" class="btn btn-sm btn-danger" @click="store.cancel(task.id)">取消</button>
      <button v-else class="btn btn-sm btn-danger" @click="store.remove(task.id)">删除</button>
    </div>
  </div>
</template>

<style scoped>
/* 任务条：不用厚卡片，改成细长行式，信息密度更高 */
.task {
  padding: 12px 14px;
  border-radius: var(--radius-sm);
  background: var(--glass-bg-soft);
  border: 1px solid var(--line);
  border-left: 2px solid var(--glass-border);
  transition: background 0.18s ease, border-color 0.18s ease;
}

.task:hover {
  background: var(--glass-bg-strong);
  border-color: var(--line-strong);
  border-left-color: var(--color-primary);
}

/* 状态决定左缘颜色 */
.task[data-status='已完成'] { border-left-color: var(--color-success); }
.task[data-status='下载失败'] { border-left-color: var(--color-danger); }
.task[data-status='已暂停'] { border-left-color: var(--color-warning); }
.task[data-status='下载中'],
.task[data-status='排队中'] { border-left-color: var(--color-primary); }

.head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-bottom: 8px;
}

.name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--font-sm);
  color: var(--color-text);
}

.bar {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.meta {
  display: flex;
  justify-content: space-between;
  gap: var(--space-3);
  font-size: var(--font-xs);
  color: var(--color-text-faint);
  font-variant-numeric: tabular-nums;
}

.error {
  font-size: var(--font-xs);
  color: var(--color-danger);
  margin-bottom: var(--space-2);
  word-break: break-all;
  opacity: 0.9;
}

.ops {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  flex-wrap: wrap;
}
</style>
