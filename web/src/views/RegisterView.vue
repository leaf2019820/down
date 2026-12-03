<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { authApi } from '@/api/client'
import type { PublicConfig } from '@/types'
import { toast } from '@/utils/toast'

const email = ref('')
const code = ref('')
const password = ref('')
const confirm = ref('')
const busy = ref(false)
const countdown = ref(0)
const sending = ref(false)

const user = useUserStore()
const router = useRouter()
const config = ref<PublicConfig | null>(null)

onMounted(async () => {
  try {
    config.value = await authApi.config()
  } catch {
    /* 忽略 */
  }
})

let timer: number | undefined

async function sendCode() {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
    toast.warning('请输入正确的邮箱')
    return
  }
  sending.value = true
  try {
    const res = await user.sendCode(email.value.trim(), 'register')
    toast.success(res.message || '验证码已发送')
    countdown.value = 60
    timer = window.setInterval(() => {
      countdown.value--
      if (countdown.value <= 0 && timer) {
        window.clearInterval(timer)
      }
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
    await user.register(email.value.trim(), code.value.trim(), password.value)
    toast.success('注册成功，请登录')
    router.push('/login')
  } catch (e: any) {
    toast.error(e.message || '注册失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>注册</h2>
      <p class="muted">需要邮箱验证码验证</p>

      <p v-if="config && !config.verify_enabled" class="warn">
        验证码服务未配置，暂时无法注册，请联系管理员
      </p>
      <p v-if="config && !config.allow_registration" class="warn">
        当前未开放注册
      </p>

      <form @submit.prevent="submit">
        <div class="field">
          <label>邮箱</label>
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
          <label>密码（至少 8 位，含字母和数字）</label>
          <input v-model="password" class="input" type="password" placeholder="••••••••" />
        </div>
        <div class="field">
          <label>确认密码</label>
          <input v-model="confirm" class="input" type="password" placeholder="••••••••" />
        </div>
        <button
          class="btn btn-primary full"
          :disabled="busy || (!!config && (!config.verify_enabled || !config.allow_registration))"
        >
          {{ busy ? '注册中…' : '注册' }}
        </button>
      </form>

      <p class="foot muted">
        已有账号？<router-link to="/login">返回登录</router-link>
      </p>
    </div>
  </div>
</template>

<style scoped>
.warn {
  padding: 10px var(--space-3);
  border-radius: var(--radius-sm);
  background: rgba(217, 119, 6, 0.08);
  border: 1px solid rgba(217, 119, 6, 0.26);
  color: #fde68a;
  font-size: var(--font-sm);
}

.narrow {
  max-width: 460px;
}

.card {
  padding: var(--space-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.card h2 {
  font-size: var(--font-xl);
  font-weight: 600;
}

.code-row {
  display: flex;
  gap: var(--space-2);
}

.code-row .input {
  flex: 1;
}

.full {
  width: 100%;
  margin-top: var(--space-2);
}

.foot {
  text-align: center;
  margin-top: var(--space-2);
}
</style>
