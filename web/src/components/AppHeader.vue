<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useThemeStore } from '@/stores/theme'

const user = useUserStore()
const theme = useThemeStore()
const router = useRouter()

function logout() {
  user.logout()
  router.push('/')
}
</script>

<template>
  <header class="header">
    <div class="container header-inner">
      <router-link to="/" class="brand">
        <span class="logo">⬇</span>
        <span>文件下载器</span>
      </router-link>

      <nav class="nav">
        <router-link to="/">首页</router-link>
        <router-link v-if="user.isLoggedIn" to="/files">我的文件</router-link>
        <router-link v-if="user.isLoggedIn" to="/trash">回收站</router-link>
        <router-link v-if="user.isLoggedIn" to="/shares">分享</router-link>
        <router-link v-if="user.isLoggedIn" to="/teams">团队</router-link>
        <router-link v-if="user.isLoggedIn" to="/stats">统计</router-link>
        <router-link v-if="user.isAdmin" to="/admin">管理后台</router-link>
        <router-link to="/about">关于</router-link>
      </nav>

      <div class="actions">
        <button
          class="theme-toggle"
          :title="theme.isDark ? '切换到浅色' : '切换到深色'"
          @click="theme.toggle()"
        >
          <!-- 深色时显示太阳，浅色时显示月亮 -->
          <svg v-if="theme.isDark" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
          </svg>
          <svg v-else viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
          </svg>
        </button>

        <template v-if="user.isLoggedIn">
          <router-link to="/account" class="user-chip" :title="'账户设置 · ' + (user.user?.email || '')">
            {{ user.displayName }}
          </router-link>
          <button class="btn btn-sm btn-ghost" @click="logout">退出</button>
        </template>
        <template v-else>
          <router-link to="/login" class="btn btn-sm btn-ghost">登录</router-link>
          <router-link to="/register" class="btn btn-sm btn-primary">注册</router-link>
        </template>
      </div>
    </div>
  </header>
</template>

<style scoped>
.header {
  position: sticky;
  top: 0;
  z-index: 50;
  background: var(--glass-bg-strong);
  backdrop-filter: blur(18px) saturate(1.3);
  -webkit-backdrop-filter: blur(18px) saturate(1.3);
  border-bottom: 1px solid var(--line);
}

.header-inner {
  display: flex;
  align-items: center;
  gap: var(--space-5);
  height: 58px;
}

/* 品牌：方块标志 + 字重对比 */
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0.5px;
  color: var(--color-text);
}

.logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: linear-gradient(160deg, #3b82f6, #1d4ed8);
  color: #ffffff;
  font-size: 15px;
  font-weight: 700;
  box-shadow: 0 3px 12px -3px rgba(37, 99, 235, 0.45);
}

/* 导航：悬停有底衬，不再用下划线 */
.nav {
  display: flex;
  align-items: center;
  gap: 2px;
  font-size: var(--font-sm);
}

.nav a {
  position: relative;
  padding: 6px 12px;
  border-radius: var(--radius-xs);
  color: var(--color-text-muted);
  transition: color 0.18s ease, background 0.18s ease;
}

.nav a:hover {
  color: var(--color-text);
  background: var(--blue-soft);
}

.nav a.router-link-active {
  color: var(--color-primary);
  background: var(--color-primary-soft);
}

.actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: auto;
}

/* 用户胶囊 */
.theme-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--panel-solid);
  color: var(--body-text);
  cursor: pointer;
  transition: color 0.18s ease, border-color 0.18s ease, background 0.18s ease;
}

.theme-toggle:hover {
  color: var(--blue);
  border-color: var(--blue);
  background: var(--blue-soft);
}

.user-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  max-width: 150px;
  padding: 5px 12px 5px 8px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--font-xs);
  color: var(--color-text-muted);
  border: 1px solid var(--glass-border);
  border-radius: 999px;
  transition: color 0.18s ease, border-color 0.18s ease, background 0.18s ease;
}

.user-chip::before {
  content: '';
  flex: 0 0 auto;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-success);
  box-shadow: 0 0 8px var(--color-success);
}

.user-chip:hover {
  color: var(--ink);
  border-color: var(--line-strong);
  background: var(--panel-muted);
}

@media (max-width: 900px) {
  .nav {
    display: none;
  }
}
</style>
