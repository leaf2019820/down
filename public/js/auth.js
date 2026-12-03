// 登录 / 注册页脚本：统一 showToast(message, type) 的参数顺序

function getToken() {
  return localStorage.getItem('token') || sessionStorage.getItem('token') || '';
}

function showToast(message, type) {
  const toastEl = document.getElementById('toast');
  if (!toastEl) {
    console.log('[toast]', message);
    return;
  }

  const toastBody = toastEl.querySelector('.toast-body');
  if (toastBody) toastBody.textContent = message;

  toastEl.classList.remove('bg-success', 'bg-danger', 'bg-warning', 'text-white');
  toastEl.classList.add(type === 'error' ? 'bg-danger'
    : type === 'warning' ? 'bg-warning' : 'bg-success');
  toastEl.classList.add('text-white');

  new bootstrap.Toast(toastEl, { animation: true, autohide: true, delay: 3000 }).show();
}

// ==================== 验证码 ====================

let codeTimer = null;
let countdown = 0;

const RESEND_INTERVAL = 60;

function startCodeCountdown() {
  const btn = document.getElementById('sendCodeBtn');
  if (!btn) return;

  countdown = RESEND_INTERVAL;
  btn.disabled = true;
  updateCodeButton();

  if (codeTimer) clearInterval(codeTimer);

  codeTimer = setInterval(function () {
    countdown--;
    updateCodeButton();
    if (countdown <= 0) {
      clearInterval(codeTimer);
      codeTimer = null;
      resetCodeButton();
    }
  }, 1000);
}

function updateCodeButton() {
  const btn = document.getElementById('sendCodeBtn');
  if (btn) btn.textContent = countdown + ' 秒后重试';
}

function resetCodeButton() {
  const btn = document.getElementById('sendCodeBtn');
  if (!btn) return;
  btn.disabled = false;
  btn.textContent = '获取验证码';
}

async function sendVerificationCode(email) {
  const btn = document.getElementById('sendCodeBtn');
  if (btn) {
    btn.disabled = true;
    btn.textContent = '发送中...';
  }

  try {
    const response = await fetch('/api/auth/send-code', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: email })
    });

    const data = await response.json().catch(function () { return {}; });

    if (response.ok) {
      showToast(data.message || '验证码已发送', 'success');
      startCodeCountdown();
    } else {
      showToast(data.error || '发送验证码失败', 'error');
      resetCodeButton();
    }
  } catch (error) {
    console.error('发送验证码错误:', error);
    showToast('发送验证码失败，请稍后重试', 'error');
    resetCodeButton();
  }
}

// ==================== 页面绑定 ====================

document.addEventListener('DOMContentLoaded', function () {
  // 已登录则显示用户信息
  const logoutBtn = document.getElementById('logoutBtn');
  if (getToken()) {
    const authButtons = document.getElementById('authButtons');
    const userInfo = document.getElementById('userInfo');
    if (authButtons) authButtons.classList.add('d-none');
    if (userInfo) userInfo.classList.remove('d-none');
  }
  if (logoutBtn) {
    logoutBtn.addEventListener('click', function (e) {
      e.preventDefault();
      localStorage.removeItem('token');
      localStorage.removeItem('user');
      sessionStorage.removeItem('token');
      sessionStorage.removeItem('user');
      window.location.href = '/';
    });
  }

  const registerForm = document.getElementById('registerForm');
  if (registerForm) {
    const sendCodeBtn = document.getElementById('sendCodeBtn');

    if (sendCodeBtn) {
      sendCodeBtn.addEventListener('click', function () {
        const email = document.getElementById('email').value.trim();
        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
          showToast('请输入正确的邮箱地址', 'error');
          return;
        }
        sendVerificationCode(email);
      });
    }

    registerForm.addEventListener('submit', async function (e) {
      e.preventDefault();

      const email = document.getElementById('email').value.trim();
      const code = document.getElementById('verifyCode').value.trim();
      const password = document.getElementById('password').value;
      const confirmPassword = document.getElementById('confirmPassword').value;

      if (password !== confirmPassword) {
        showToast('两次输入的密码不一致', 'error');
        return;
      }

      try {
        const response = await fetch('/api/auth/register', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ email: email, code: code, password: password })
        });

        const data = await response.json().catch(function () { return {}; });

        if (response.ok) {
          showToast('注册成功，即将跳转登录', 'success');
          setTimeout(function () { window.location.href = '/auth/login.html'; }, 1200);
        } else {
          showToast(data.error || '注册失败', 'error');
        }
      } catch (error) {
        console.error('注册错误:', error);
        showToast('注册失败，请稍后重试', 'error');
      }
    });
  }

  const loginForm = document.getElementById('loginForm');
  if (loginForm) {
    loginForm.addEventListener('submit', async function (e) {
      e.preventDefault();

      const email = document.getElementById('email').value.trim();
      const password = document.getElementById('password').value;
      const rememberMe = document.getElementById('rememberMe');

      try {
        const response = await fetch('/api/auth/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ email: email, password: password })
        });

        const data = await response.json().catch(function () { return {}; });

        if (!response.ok) {
          showToast(data.error || '登录失败', 'error');
          return;
        }

        if (rememberMe && rememberMe.checked) {
          localStorage.setItem('token', data.token);
        } else {
          sessionStorage.setItem('token', data.token);
        }
        localStorage.setItem('user', JSON.stringify(data.user));

        showToast('登录成功', 'success');
        setTimeout(function () { window.location.href = '/'; }, 800);
      } catch (error) {
        console.error('登录错误:', error);
        showToast('登录失败，请稍后重试', 'error');
      }
    });
  }
});
