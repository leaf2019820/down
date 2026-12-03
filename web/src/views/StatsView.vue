<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { StatsSummary } from '@/types'
import { formatBytes, formatDate } from '@/utils/format'
import { toast } from '@/utils/toast'

const data = ref<StatsSummary | null>(null)
const loading = ref(true)

async function load() {
  loading.value = true
  try {
    data.value = await api.get<StatsSummary>('/api/stats/summary?days=14')
  } catch (e: any) {
    toast.error(e.message || '加载失败')
  } finally {
    loading.value = false
  }
}

function barWidth(value: number, max: number): string {
  if (max <= 0) return '0%'
  return Math.max(2, Math.round((value / max) * 100)) + '%'
}

onMounted(load)
</script>

<template>
  <div class="container">
    <div class="glass panel">
      <h2>统计</h2>

      <p v-if="loading" class="empty">加载中…</p>
      <template v-else-if="data">
        <div class="stats">
          <div class="stat glass-soft"><span class="k">文件数</span><span class="v">{{ data.file_count }}</span></div>
          <div class="stat glass-soft"><span class="k">占用空间</span><span class="v">{{ formatBytes(data.total_bytes) }}</span></div>
          <div class="stat glass-soft"><span class="k">完成任务</span><span class="v">{{ data.total_tasks }}</span></div>
        </div>

        <h4>近 14 天下载趋势</h4>
        <div class="chart">
          <p v-if="data.trend.length === 0" class="empty">暂无数据</p>
          <div v-for="p in data.trend" :key="p.date" class="bar-row">
            <span class="date">{{ p.date.slice(5) }}</span>
            <div class="track">
              <div class="fill" :style="{ width: barWidth(p.downloads, Math.max(...data.trend.map(x => x.downloads), 1)) }"></div>
            </div>
            <span class="num">{{ p.downloads }}</span>
          </div>
        </div>

        <h4>热门文件</h4>
        <p v-if="data.hot_files.length === 0" class="empty">暂无数据</p>
        <div v-else class="hot">
          <div v-for="f in data.hot_files" :key="f.id" class="hot-row">
            <span class="name">{{ f.filename }}</span>
            <span class="muted small">{{ formatBytes(f.size) }}</span>
            <span class="badge">{{ f.ref_count }} 次</span>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.panel { padding: var(--space-4); display: flex; flex-direction: column; gap: var(--space-4); }
.panel h2 { font-size: var(--font-lg); }
.panel h4 { color: var(--color-primary); font-size: var(--font-sm); margin-top: var(--space-3); }
.stats { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: var(--space-3); }
.stat { padding: var(--space-3); display: flex; flex-direction: column; gap: 4px; }
.stat .k { font-size: var(--font-xs); color: var(--color-text-muted); }
.stat .v { font-size: var(--font-lg); font-weight: 600; }
.chart { display: flex; flex-direction: column; gap: 6px; }
.bar-row { display: flex; align-items: center; gap: var(--space-2); font-size: var(--font-xs); }
.date { width: 44px; color: var(--color-text-muted); }
.track { flex: 1; height: 10px; background: var(--bar-track); border-radius: 999px; overflow: hidden; }
.fill { height: 100%; background: linear-gradient(90deg, var(--color-primary), var(--color-accent)); border-radius: 999px; transition: width .3s ease; }
.num { width: 40px; text-align: right; color: var(--color-text-muted); }
.hot { display: flex; flex-direction: column; }
.hot-row { display: flex; align-items: center; gap: var(--space-3); padding: 8px 0; border-bottom: 1px solid rgba(255,255,255,.08); }
.hot-row .name { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.small { font-size: var(--font-xs); }
</style>
