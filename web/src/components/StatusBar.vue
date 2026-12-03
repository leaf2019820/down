<script setup lang="ts">
import { computed } from 'vue'
import type { SystemStatus, VisitorLocation } from '@/types'
import { formatBytes, formatUptime } from '@/utils/format'

const props = defineProps<{
  status: SystemStatus | null
  visitor: VisitorLocation | null
}>()

function color(usage: number): string {
  if (usage >= 80) return 'var(--color-danger)'
  if (usage >= 60) return 'var(--color-warning)'
  return 'var(--color-success)'
}

const cpu = computed(() => props.status?.cpu_usage ?? 0)
const memory = computed(() => props.status?.memory_usage ?? 0)
const disk = computed(() => props.status?.disk_usage ?? 0)

// 服务器位置：城市 · 运营商
const serverPlace = computed(() => {
  const loc = props.status?.location
  if (!loc) return ''
  const parts = [loc.city, loc.regionName].filter((v) => v && v !== '[]')
  return parts.join(' · ')
})

// 访客位置：由后端按请求方 IP 查询
const visitorPlace = computed(() => {
  const loc = props.visitor?.location
  if (!loc) return ''
  const parts = [loc.city, loc.regionName].filter((v) => v && v !== '[]')
  return parts.join(' · ')
})
</script>

<template>
  <footer class="status-bar">
    <div class="container status-inner">
      <span v-if="!status" class="muted">正在获取系统状态…</span>
      <template v-else>
        <span class="item">CPU <b :style="{ color: color(cpu) }">{{ cpu.toFixed(1) }}%</b><em>({{ status.cpu_cores }}核)</em></span>
        <span class="item">内存 <b :style="{ color: color(memory) }">{{ memory.toFixed(1) }}%</b><em>{{ formatBytes(status.memory_used) }} / {{ formatBytes(status.memory_total) }}</em></span>
        <span class="item">磁盘 <b :style="{ color: color(disk) }">{{ disk.toFixed(1) }}%</b><em>{{ formatBytes(status.disk_used) }}</em></span>
        <span class="item">任务 <b>{{ status.active_tasks }}</b></span>
        <span class="item">运行 <b>{{ formatUptime(status.app_uptime) }}</b></span>
        <span v-if="serverPlace" class="item" title="服务器所在位置">
          服务器 <b>{{ serverPlace }}</b>
        </span>
        <span v-if="visitorPlace" class="item" :title="'您的 IP：' + visitor?.ip">
          您位于 <b>{{ visitorPlace }}</b>
        </span>
        <span class="spacer"></span>
        <span class="item host" :title="'容器主机名：' + status.hostname">
          主机 <b>{{ status.hostname }}</b>
        </span>
      </template>
    </div>

    <div class="container copyright">
      <span>© 2026 小小若溪</span>
      <a
        href="https://beian.miit.gov.cn/"
        target="_blank"
        rel="noopener noreferrer"
      >桂ICP备2025071467号</a>
    </div>
  </footer>
</template>

<style scoped>
/* 状态栏：底部一条细窄信息带，不用卡片化 */
.status-bar {
  border-top: 1px solid var(--line);
  background: var(--glass-bg-strong);
  backdrop-filter: blur(16px) saturate(1.3);
  -webkit-backdrop-filter: blur(16px) saturate(1.3);
  font-size: var(--font-xs);
}

.status-inner {
  display: flex;
  align-items: center;
  gap: var(--space-5);
  padding: 9px 0;
  flex-wrap: wrap;
}

.item {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--color-text-faint);
  letter-spacing: 0.2px;
}

.item b {
  color: var(--color-text-muted);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.item em {
  font-style: normal;
  color: var(--color-text-faint);
  opacity: 0.75;
  font-variant-numeric: tabular-nums;
}

/* 主机名：弱化显示，避免像无意义乱码 */
.host b {
  font-family: ui-monospace, 'SFMono-Regular', Menlo, monospace;
  font-size: 10.5px;
  font-weight: 400;
  letter-spacing: 0;
  opacity: 0.8;
  max-width: 110px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 版权行 */
.copyright {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 0 0 10px;
  font-size: 11px;
  color: var(--color-text-faint);
  flex-wrap: wrap;
}

.copyright a {
  color: var(--color-text-faint);
  transition: color 0.18s ease;
}

.copyright a:hover {
  color: var(--color-primary);
}

/* 分隔点 */
.item + .item::before {
  content: '';
  width: 1px;
  height: 10px;
  margin-right: 2px;
  background: var(--line);
}
</style>
