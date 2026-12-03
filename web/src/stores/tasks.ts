import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { TaskItem, ProgressEvent } from '@/types'

interface LiveProgress {
  percent: number
  speed: number
  loaded: number
  total: number
  status: string
  error?: string
}

export const useTaskStore = defineStore('tasks', {
  state: () => ({
    tasks: [] as TaskItem[],
    live: {} as Record<string, LiveProgress>,
    loading: false,
    connected: false
  }),
  getters: {
    active: (s) =>
      s.tasks.filter((t) => ['queued', 'downloading', 'paused', 'processing'].includes(t.status)),
    finished: (s) => s.tasks.filter((t) => ['completed', 'failed', 'cancelled'].includes(t.status))
  },
  actions: {
    async refresh() {
      this.loading = true
      try {
        this.tasks = await api.get<TaskItem[]>('/api/history')
      } finally {
        this.loading = false
      }
    },
    async create(urls: string[]) {
      const created: TaskItem[] = []
      for (const url of urls) {
        try {
          await api.post('/api/download', { url })
          created.push({ url } as TaskItem)
        } catch (e: any) {
          throw new Error(e.message || '创建任务失败')
        }
      }
      await this.refresh()
      return created.length
    },
    async pause(id: string) {
      await api.post(`/api/tasks/${id}/pause`)
      await this.refresh()
    },
    async resume(id: string) {
      await api.post(`/api/tasks/${id}/resume`)
      await this.refresh()
    },
    async retry(id: string) {
      await api.post(`/api/tasks/${id}/retry`)
      await this.refresh()
    },
    async cancel(id: string) {
      await api.del(`/api/tasks/${id}`)
      await this.refresh()
    },
    async remove(id: string) {
      await api.del(`/api/delete-record/${id}`)
      await this.refresh()
    },
    // SSE 实时进度
    connect() {
      if (this.connected) return
      this.connected = true

      const source = new EventSource('/api/events')
      source.onmessage = (ev) => {
        try {
          const data: ProgressEvent = JSON.parse(ev.data)
          const entries = Object.entries(this.live)
          // 事件不带 taskId 时按状态更新所有进行中的任务
          for (const t of this.tasks) {
            if (data.status === 'completed' || data.status === 'failed') {
              if (this.live[t.id]) {
                this.live[t.id] = { ...this.live[t.id], ...data }
              }
            }
          }
          void entries
        } catch {
          /* 忽略心跳与解析失败 */
        }
      }
      source.onerror = () => {
        source.close()
        this.connected = false
        setTimeout(() => this.connect(), 5000)
      }
    }
  }
})
