<script setup lang="ts">
import { ref } from 'vue'
import { useUserStore } from '@/stores/user'
import { authApi } from '@/api/client'
import { toast } from '@/utils/toast'

const user = useUserStore()

// 修改密码
const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const pwdCode = ref('')
const useCodeForPwd = ref(false)
const pwdBusy = ref(false)

// 变更邮箱
const newEmail = ref('')
const emailCode = ref('')
const emailPassword = ref('')
const emailBusy = ref(false)
const emailSending = ref(false)
const emailCountdown = ref(0)

let timer: number | undefined

async function changePassword() {
  if (newPassword.value !== confirmPassword.value) {
    toast.warning('两次输入的新密码不一致')
    return
  }
  if (newPassword.value.length < 8) {
    toast.warning('新密码至少 8 位')
    return
  }

  pwdBusy.value = true
  try {
    await authApi.changePassword({
      old_password: useCodeForPwd.value ? undefined : oldPassword.value,
      new_password: newPassword.value,
      code: useCodeForPwd.value ? pwdCode.value.trim() : undefined
    })
    toast.success('密码已更新')
    oldPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    pwdCode.value = ''
  } catch (e: any) {
    toast.error(e.message || '修改失败')
  } finally {
    pwdBusy.value = false
  }
}

async function sendEmailCode() {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(newEmail.value)) {
    toast.warning('请输入正确的新邮箱')
    return
  }
  emailSending.value = true
  try {
    const res = await authApi.sendCode(newEmail.value.trim(), 'change')
    toast.success(res.message || '验证码已发送到新邮箱')
    emailCountdown.value = 60
    timer = window.setInterval(() => {
      emailCountdown.value--
      if (emailCountdown.value <= 0 && timer) window.clearInterval(timer)
    }, 1000)
  } catch (e: any) {
    toast.error(e.message || '发送失败')
  } finally {
    emailSending.value = false
  }
}

async function changeEmail() {
  emailBusy.value = true
  try {
    await authApi.changeEmail({
      new_email: newEmail.value.trim(),
      code: emailCode.value.trim(),
      password: emailPassword.value
    })
    toast.success('邮箱已更新，请重新登录')
    setTimeout(() => {
      user.logout()
    }, 1200)
  } catch (e: any) {
    toast.error(e.message || '变更失败')
  } finally {
    emailBusy.value = false
  }
}
</script>

<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>账户设置</h2>
      <p class="muted">当前账号：{{ user.displayName }}（{{ user.user?.email }}）</p>

      <section>
        <h4>修改密码</h4>
        <label class="check">
          <input v-model="useCodeForPwd" type="checkbox" />
          使用邮箱验证码代替原密码
        </label>

        <div v-if="!useCodeForPwd" class="field">
          <label>原密码</label>
          <input v-model="oldPassword" class="input" type="password" placeholder="••••••••" />
        </div>
        <div v-else class="field">
          <label>验证码</label>
          <input v-model="pwdCode" class="input" maxlength="6" placeholder="发送到当前邮箱" />
        </div>

        <div class="field">
          <label>新密码（至少 8 位，含字母和数字）</label>
          <input v-model="newPassword" class="input" type="password" placeholder="••••••••" />
        </div>
        <div class="field">
          <label>确认新密码</label>
          <input v-model="confirmPassword" class="input" type="password" placeholder="••••••••" />
        </div>

        <button class="btn btn-primary" :disabled="pwdBusy" @click="changePassword">
          {{ pwdBusy ? '提交中…' : '更新密码' }}
        </button>
      </section>

      <section>
        <h4>变更邮箱</h4>
        <div class="field">
          <label>新邮箱</label>
          <div class="code-row">
            <input v-model="newEmail" class="input" type="email" placeholder="new@example.com" />
            <button type="button" class="btn btn-sm" :disabled="emailCountdown > 0 || emailSending" @click="sendEmailCode">
              {{ emailCountdown > 0 ? emailCountdown + 's' : emailSending ? '发送中…' : '获取验证码' }}
            </button>
          </div>
        </div>
        <div class="field">
          <label>新邮箱验证码</label>
          <input v-model="emailCode" class="input" maxlength="6" placeholder="6 位数字" />
        </div>
        <div class="field">
          <label>当前密码（确认身份）</label>
          <input v-model="emailPassword" class="input" type="password" placeholder="••••••••" />
        </div>
        <button class="btn btn-primary" :disabled="emailBusy" @click="changeEmail">
          {{ emailBusy ? '提交中…' : '变更邮箱' }}
        </button>
      </section>
    </div>
  </div>
</template>

<style scoped>
.narrow { max-width: 520px; }
.card { padding: var(--space-5); display: flex; flex-direction: column; gap: var(--space-4); }
.card h2 { font-size: var(--font-lg); font-weight: 600; }
section { border-top: 1px solid var(--line); padding-top: var(--space-4); }
section h4 {
  color: var(--color-primary);
  font-size: var(--font-xs);
  letter-spacing: 1px;
  text-transform: uppercase;
  margin-bottom: var(--space-3);
}
.check { display: flex; align-items: center; gap: 8px; font-size: var(--font-sm); color: var(--color-text-muted); margin-bottom: var(--space-3); }
.code-row { display: flex; gap: var(--space-2); }
.code-row .input { flex: 1; }
</style>
