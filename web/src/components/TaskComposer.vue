<script setup lang="ts">
import { ref } from 'vue'
import { useTaskStore } from '@/stores/tasks'
import { toast } from '@/utils/toast'

const store = useTaskStore()
const text = ref('')
const busy = ref(false)
const dragging = ref(false)

function parseUrls(input: string): string[] {
  return input
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
}

async function submit() {
  const urls = parseUrls(text.value)
  if (urls.length === 0) {
    toast.warning('请输入下载链接')
    return
  }
  const invalid = urls.filter((u) => !/^https?:\/\//i.test(u))
  if (invalid.length > 0) {
    toast.error('以下链接格式不正确：' + invalid[0])
    return
  }

  busy.value = true
  try {
    const count = await store.create(urls)
    text.value = ''
    toast.success(`已提交 ${count} 个下载任务`)
  } catch (e: any) {
    toast.error(e.message || '提交失败')
  } finally {
    busy.value = false
  }
}

// 拖拽 .txt 文件批量导入
async function onDrop(ev: DragEvent) {
  dragging.value = false
  const file = ev.dataTransfer?.files?.[0]
  if (!file) return
  if (file.size > 512 * 1024) {
    toast.error('文件过大（限制 512KB）')
    return
  }
  const content = await file.text()
  const urls = parseUrls(content)
  if (urls.length === 0) {
    toast.warning('文件里没有有效链接')
    return
  }
  text.value = urls.join('\n')
  toast.success(`已从 ${file.name} 导入 ${urls.length} 条链接`)
}
</script>

<template>
  <section
    class="composer glass"
    :class="{ dragging }"
    @dragover.prevent="dragging = true"
    @dragleave.prevent="dragging = false"
    @drop.prevent="onDrop"
  >
    <textarea
      v-model="text"
      class="input"
      rows="5"
      placeholder="粘贴下载直链，每行一个，支持 HTTP/HTTPS&#10;也可以把 .txt 文件拖到这里批量导入"
    ></textarea>

    <div class="bottom">
      <span class="muted">{{ parseUrls(text).length }} 条链接</span>
      <span class="spacer"></span>
      <button class="btn btn-primary" :disabled="busy" @click="submit">
        {{ busy ? '提交中…' : '开始下载' }}
      </button>
    </div>

    <div v-if="dragging" class="overlay">松开以导入链接文件</div>
  </section>
</template>

<style scoped>
.composer {
  position: relative;
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.composer.dragging {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-soft), var(--glass-shadow);
}

.composer.dragging::after {
  content: '松开以导入链接';
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-lg);
  background: var(--glass-bg-strong);
  color: var(--color-primary);
  font-size: var(--font-sm);
  letter-spacing: 1px;
  z-index: 3;
}

.bottom {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}
</style>
