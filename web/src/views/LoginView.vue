<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { authApi } from '@/api/client'
import type { PublicConfig } from '@/types'
import { toast } from '@/utils/toast'

const email = ref('')
const password = ref('')
const code = ref('')
const mode = ref<'password' | 'code'>('password')
const busy = ref(false)
const sending = ref(false)
const countdown = ref(0)
const config = ref<PublicConfig | null>(null)

const user = useUserStore()
const router = useRouter()
const route = useRoute()

let timer: number | undefined

onMounted(async () => {
  try {
    config.value = await authApi.config()
    if (!config.value.verify_enabled) {
      mode.value = 'password'
    }
  } catch {
    /* 忽略 */
  }
})

async function sendCode() {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
    toast.warning('请输入正确的邮箱')
    return
  }
  sending.value = true
  try {
    const res = await authApi.sendCode(email.value.trim(), 'login')
    toast.success(res.message || '验证码已发送')
    countdown.value = 60
    timer = window.setInterval(() => {
      countdown.value--
      if (countdown.value <= 0 && timer) window.clearInterval(timer)
    }, 1000)
  } catch (e: any) {
    toast.error(e.message || '发送失败')
  } finally {
    sending.value = false
  }
}

async function submit() {
  if (!email.value) {
    toast.warning('请输入邮箱')
    return
  }
  if (mode.value === 'password' && !password.value) {
    toast.warning('请输入密码')
    return
  }
  if (mode.value === 'code' && !code.value) {
    toast.warning('请输入验证码')
    return
  }

  busy.value = true
  try {
    const payload =
      mode.value === 'password'
        ? { email: email.value.trim(), password: password.value }
        : { email: email.value.trim(), code: code.value.trim() }

    const data = await authApi.login(payload)
    user.setSession(data.token, data.user)
    toast.success('登录成功')
    router.push((route.query.redirect as string) || '/')
  } catch (e: any) {
    toast.error(e.message || '登录失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>登录</h2>

      <div class="switcher">
        <button :class="{ active: mode === 'password' }" @click="mode = 'password'">密码登录</button>
        <button
          :class="{ active: mode === 'code' }"
          :disabled="!!config && !config.verify_enabled"
          :title="config && !config.verify_enabled ? '验证码服务未配置' : ''"
          @click="mode = 'code'"
        >验证码登录</button>
      </div>

      <form @submit.prevent="submit">
        <div class="field">
          <label>邮箱</label>
          <input v-model="email" class="input" type="email" autocomplete="username" placeholder="you@example.com" />
        </div>

        <div v-if="mode === 'password'" class="field">
          <label>密码</label>
          <input v-model="password" class="input" type="password" autocomplete="current-password" placeholder="••••••••" />
        </div>

        <div v-else class="field">
          <label>邮箱验证码</label>
          <div class="code-row">
            <input v-model="code" class="input" maxlength="6" inputmode="numeric" placeholder="6 位数字" />
            <button type="button" class="btn btn-sm" :disabled="countdown > 0 || sending" @click="sendCode">
              {{ countdown > 0 ? countdown + 's' : sending ? '发送中…' : '获取验证码' }}
            </button>
          </div>
        </div>

        <button class="btn btn-primary full" :disabled="busy">
          {{ busy ? '登录中…' : '登录' }}
        </button>
      </form>

      <p class="foot muted">
        <router-link v-if="!config || config.allow_password_reset" to="/reset">忘记密码？</router-link>
        <span class="sep">·</span>
        <router-link v-if="!config || config.allow_registration" to="/register">注册新账号</router-link>
      </p>
    </div>
  </div>
</template>

<style scoped>
.narrow { max-width: 460px; }
.card { padding: var(--space-5); display: flex; flex-direction: column; gap: var(--space-3); }
.card h2 {
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.3px;
  padding-bottom: var(--space-3);
  border-bottom: 1px solid var(--line);
}
.full { width: 100%; margin-top: var(--space-2); }
.foot { text-align: center; margin-top: var(--space-2); display: flex; justify-content: center; gap: 8px; }
.sep { opacity: 0.4; }

.switcher {
  display: flex;
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-sm);
  background: var(--panel-muted);
  border: 1px solid var(--glass-border);
  margin-bottom: var(--space-2);
}
.switcher button {
  flex: 1;
  padding: 8px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-muted);
  font-family: inherit;
  font-size: var(--font-sm);
  cursor: pointer;
}
.switcher button.active {
  background: var(--panel-solid);
  color: var(--color-text);
}
.switcher button:disabled { opacity: 0.4; cursor: not-allowed; }

.code-row { display: flex; gap: var(--space-2); }
.code-row .input { flex: 1; }
</style>
