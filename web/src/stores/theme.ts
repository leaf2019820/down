import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export type ThemeMode = 'light' | 'dark'

const STORAGE_KEY = 'down_theme'

function systemPrefersDark(): boolean {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false
}

/** 读取用户选择；没有选择时跟随系统，系统也没有偏好则浅色 */
function resolveInitial(): ThemeMode {
  const saved = localStorage.getItem(STORAGE_KEY)
  if (saved === 'light' || saved === 'dark') return saved
  return systemPrefersDark() ? 'dark' : 'light'
}

export const useThemeStore = defineStore('theme', () => {
  const mode = ref<ThemeMode>(resolveInitial())

  const isDark = computed(() => mode.value === 'dark')

  function apply(next: ThemeMode) {
    mode.value = next
    document.documentElement.setAttribute('data-theme', next)
  }

  function toggle() {
    const next: ThemeMode = mode.value === 'dark' ? 'light' : 'dark'
    apply(next)
    localStorage.setItem(STORAGE_KEY, next)
  }

  function init() {
    // 首屏脚本已设置过一次，这里只做同步，避免闪烁
    const attr = document.documentElement.getAttribute('data-theme')
    if (attr === 'light' || attr === 'dark') {
      mode.value = attr
    } else {
      apply(mode.value)
    }
  }

  return { mode, isDark, toggle, init, apply }
})
