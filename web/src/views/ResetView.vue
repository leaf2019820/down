<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { authApi } from '@/api/client'
import { toast } from '@/utils/toast'

const email = ref('')
const code = ref('')
const password = ref('')
const confirm = ref('')
const busy = ref(false)
const sending = ref(false)
const countdown = ref(0)
const done = ref(false)

const router = useRouter()
let timer: number | undefined

async function sendCode() {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
    toast.warning('请输入正确的邮箱')
    return
  }
  sending.value = true
  try {
    const res = await authApi.sendCode(email.value.trim(), 'reset')
    toast.success(res.message || '如果该邮箱已注册，验证码已发送')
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
  if (password.value !== confirm.value) {
    toast.warning('两次输入的密码不一致')
    return
  }
  if (password.value.length < 8) {
    toast.warning('密码至少 8 位')
    return
  }
  busy.value = true
  try {
    await authApi.resetPassword(email.value.trim(), code.value.trim(), password.value)
    done.value = true
    toast.success('密码已重置')
    setTimeout(() => router.push('/login'), 1500)
  } catch (e: any) {
    toast.error(e.message || '重置失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>找回密码</h2>
      <p class="muted">通过邮箱验证码重置密码</p>

      <form v-if="!done" @submit.prevent="submit">
        <div class="field">
          <label>注册邮箱</label>
          <div class="code-row">
            <input v-model="email" class="input" type="email" placeholder="you@example.com" />
            <button type="button" class="btn btn-sm" :disabled="countdown > 0 || sending" @click="sendCode">
              {{ countdown > 0 ? countdown + 's' : sending ? '发送中…' : '获取验证码' }}
            </button>
          </div>
        </div>
        <div class="field">
          <label>验证码</label>
          <input v-model="code" class="input" maxlength="6" inputmode="numeric" placeholder="6 位数字" />
        </div>
        <div class="field">
          <label>新密码（至少 8 位，含字母和数字）</label>
          <input v-model="password" class="input" type="password" placeholder="••••••••" />
        </div>
        <div class="field">
          <label>确认新密码</label>
          <input v-model="confirm" class="input" type="password" placeholder="••••••••" />
        </div>
        <button class="btn btn-primary full" :disabled="busy">
          {{ busy ? '提交中…' : '重置密码' }}
        </button>
      </form>

      <p v-else class="done">密码已重置，即将跳转登录…</p>

      <p class="foot muted"><router-link to="/login">返回登录</router-link></p>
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
.foot { text-align: center; margin-top: var(--space-2); }
.code-row { display: flex; gap: var(--space-2); }
.code-row .input { flex: 1; }
.done { text-align: center; color: var(--color-success); padding: var(--space-4); }
</style>
