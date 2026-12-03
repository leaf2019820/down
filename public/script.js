// ==================== 工具函数 ====================

function getToken() {
  return localStorage.getItem('token') || sessionStorage.getItem('token') || '';
}

function authHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const token = getToken();
  if (token) headers['Authorization'] = 'Bearer ' + token;
  return headers;
}

async function parseError(response, fallback) {
  try {
    const data = await response.json();
    return data.error || data.message || fallback;
  } catch (e) {
    return fallback;
  }
}

function setText(id, value) {
  const element = document.getElementById(id);
  if (element) element.textContent = value;
}

// ==================== 用户状态 ====================

const userState = {
  isLoggedIn: false,
  user: null,

  init() {
    if (getToken()) {
      this.checkLoginStatus();
    } else {
      this.updateUI();
      loadHistory();
    }
  },

  async checkLoginStatus() {
    try {
      const response = await fetch('/api/auth/check', { headers: authHeaders() });
      if (response.ok) {
        const data = await response.json();
        this.isLoggedIn = true;
        this.user = data.user;
        this.updateUI();
        loadHistory();
        return;
      }
      this.logout(true);
    } catch (error) {
      console.error('检查登录状态失败:', error);
      loadHistory();
    }
  },

  logout(silent) {
    this.user = null;
    this.isLoggedIn = false;
    localStorage.removeItem('token');
    localStorage.removeItem('user');
    sessionStorage.removeItem('token');
    sessionStorage.removeItem('user');
    if (!silent) window.location.href = '/';
  },

  updateUI() {
    const authButtons = document.getElementById('authButtons');
    const userInfo = document.getElementById('userInfo');
    const username = document.getElementById('username');

    if (this.isLoggedIn && this.user) {
      if (authButtons) authButtons.classList.add('d-none');
      if (userInfo) userInfo.classList.remove('d-none');
      if (username) username.textContent = this.user.username || this.user.email;
    } else {
      if (authButtons) authButtons.classList.remove('d-none');
      if (userInfo) userInfo.classList.add('d-none');
    }
  }
};

// ==================== 页面启动 ====================

document.addEventListener('DOMContentLoaded', function () {
  const toastEl = document.getElementById('toast');
  window.showToast = function (message, type) {
    if (!toastEl) return;
    const toastBody = toastEl.querySelector('.toast-body');
    if (toastBody) toastBody.textContent = message;
    toastEl.style.backgroundColor = type === 'error' ? '#ef4444'
      : type === 'warning' ? '#f59e0b' : '#22c55e';
    new bootstrap.Toast(toastEl, { animation: true, autohide: true, delay: 3000 }).show();
  };

  userState.init();

  const logoutBtn = document.getElementById('logoutBtn');
  if (logoutBtn) {
    logoutBtn.addEventListener('click', function () { userState.logout(); });
  }

  initSystemMonitor();
});

// ==================== 下载任务 ====================

const urlInput = document.getElementById('urlInput');
const downloadBtn = document.getElementById('downloadBtn');
const historyList = document.getElementById('historyList');
const activeTasksList = document.getElementById('activeTasksList');

// taskId -> { intervalId, domElement }
const activeTasks = new Map();

const EMPTY_TASKS_HTML = '<div class="empty-tasks text-center py-4">'
  + '<i class="bi bi-inbox text-muted" style="font-size: 2rem;"></i>'
  + '<p class="text-muted mt-2 mb-0">当前暂无下载任务</p></div>';

function showEmptyTasks() {
  if (activeTasksList) activeTasksList.innerHTML = EMPTY_TASKS_HTML;
}

if (activeTasksList) showEmptyTasks();

function showInputAlert(message) {
  const modalEl = document.getElementById('inputAlertModal');
  if (!modalEl) {
    showToast(message, 'warning');
    return;
  }
  const content = modalEl.querySelector('.input-alert-message');
  if (content) content.textContent = message;
  bootstrap.Modal.getOrCreateInstance(modalEl).show();
}

if (downloadBtn) {
  downloadBtn.addEventListener('click', async function () {
    const input = urlInput.value.trim();
    if (!input) {
      showInputAlert('请输入下载链接');
      return;
    }

    const urls = input.split(/\r?\n/).map(function (u) { return u.trim(); }).filter(Boolean);
    if (urls.length === 0) {
      showInputAlert('请输入有效的下载链接');
      return;
    }

    const invalid = urls.filter(function (u) { return !/^https?:\/\//i.test(u); });
    if (invalid.length > 0) {
      showInputAlert('以下链接格式不正确（需以 http/https 开头）：\n' + invalid.join('\n'));
      return;
    }

    urlInput.value = '';

    for (const url of urls) {
      try {
        const response = await fetch('/download', {
          method: 'POST',
          headers: authHeaders({ 'Content-Type': 'application/json' }),
          body: JSON.stringify({ url: url })
        });

        if (!response.ok) throw new Error(await parseError(response, '下载请求失败'));

        const data = await response.json();
        const taskElement = createTaskElement(data.taskId, data.filename);
        if (activeTasksList) activeTasksList.appendChild(taskElement);

        const intervalId = trackProgress(data.taskId, taskElement);
        activeTasks.set(data.taskId, { intervalId: intervalId, domElement: taskElement });
      } catch (error) {
        console.error('下载请求失败:', error);
        showToast(error.message, 'error');
      }
    }
  });
}
function createTaskElement(taskId, filename) {
  if (activeTasks.size === 0 && activeTasksList) activeTasksList.innerHTML = '';

  const taskElement = document.createElement('div');
  taskElement.className = 'active-task';
  taskElement.innerHTML = '<div class="task-header">'
    + '<span class="task-filename"></span>'
    + '<button class="cancel-btn" data-task-id="' + taskId + '">'
    + '<i class="bi bi-x-circle me-1"></i>取消</button></div>'
    + '<div class="progress-bar"><div class="progress" style="width: 0%"></div></div>'
    + '<div class="progress-info">'
    + '<span>已下载：<span class="percent">0%</span></span>'
    + '<span>速度：<span class="speed">0MB/s</span></span>'
    + '<span>预计完成：<span class="eta">未知</span></span>'
    + '<span>总大小：<span class="totalSize">0MB</span></span>'
    + '</div>';

  // 用 textContent 写入文件名，避免 XSS
  const nameEl = taskElement.querySelector('.task-filename');
  if (nameEl) nameEl.textContent = filename;

  bindCancelTaskEvent(taskId, taskElement.querySelector('.cancel-btn'));
  return taskElement;
}

function bindCancelTaskEvent(taskId, cancelBtn) {
  if (!cancelBtn) return;

  cancelBtn.addEventListener('click', function () {
    const modalEl = document.getElementById('cancelModal');
    if (!modalEl) {
      confirmCancel(taskId);
      return;
    }

    const modal = bootstrap.Modal.getOrCreateInstance(modalEl);
    const confirmBtn = document.getElementById('cancelModalConfirm');
    if (confirmBtn) {
      const fresh = confirmBtn.cloneNode(true);
      confirmBtn.parentNode.replaceChild(fresh, confirmBtn);
      fresh.addEventListener('click', function () {
        modal.hide();
        confirmCancel(taskId);
      });
    }
    modal.show();
  });
}

async function confirmCancel(taskId) {
  try {
    const response = await fetch('/cancel-download/' + encodeURIComponent(taskId), {
      method: 'DELETE',
      headers: authHeaders()
    });
    if (!response.ok) throw new Error(await parseError(response, '取消失败'));

    const task = activeTasks.get(taskId);
    if (task) {
      clearInterval(task.intervalId);
      activeTasks.delete(taskId);
      if (task.domElement) task.domElement.remove();
      if (activeTasks.size === 0) showEmptyTasks();
    }
    loadHistory();
    showToast('任务已取消', 'warning');
  } catch (error) {
    console.error('取消失败:', error);
    showToast('取消失败：' + error.message, 'error');
  }
}

// 终态判断：避免对已结束的任务无限轮询
function isTerminalStatus(status) {
  return status === 'completed' || status === 'failed' || status === 'cancelled'
    || status === 'not_found' || status === 'forbidden' || status === 'error';
}

function stopTracking(taskId, taskElement) {
  const task = activeTasks.get(taskId);
  if (task) clearInterval(task.intervalId);
  activeTasks.delete(taskId);
  if (taskElement) taskElement.remove();
  if (activeTasks.size === 0) showEmptyTasks();
}

function trackProgress(taskId, taskElement) {
  const intervalId = setInterval(async function () {
    try {
      const response = await fetch('/progress/' + encodeURIComponent(taskId), { headers: authHeaders() });
      if (!response.ok) throw new Error('获取进度失败');

      const progress = await response.json();

      if (progress.status === 'completed') {
        stopTracking(taskId, taskElement);
        loadHistory();
        showToast('下载完成', 'success');
        return;
      }

      if (isTerminalStatus(progress.status)) {
        stopTracking(taskId, taskElement);
        loadHistory();
        if (progress.status === 'failed') {
          showToast('下载失败：' + (progress.error || '未知错误'), 'error');
        } else if (progress.status === 'cancelled') {
          showToast('任务已取消', 'warning');
        } else {
          showToast(progress.error || '任务不存在', 'error');
        }
        return;
      }

      const percentSpan = taskElement.querySelector('.percent');
      const speedSpan = taskElement.querySelector('.speed');
      const progressBar = taskElement.querySelector('.progress');
      const etaSpan = taskElement.querySelector('.eta');
      const totalSizeSpan = taskElement.querySelector('.totalSize');

      const total = progress.total || 0;
      const loaded = progress.loaded || 0;
      const speed = progress.speed || 0;

      const totalSizeMB = total > 0 ? (total / 1024 / 1024).toFixed(2) : '未知';
      const remaining = total - loaded;
      const speedBytes = speed * 1024 * 1024;
      const seconds = speedBytes > 0 && remaining > 0 ? Math.floor(remaining / speedBytes) : 0;

      let eta = '未知';
      if (seconds > 0) {
        const h = Math.floor(seconds / 3600);
        const m = Math.floor((seconds % 3600) / 60);
        const s = seconds % 60;
        const parts = [];
        if (h > 0) parts.push(h + '小时');
        if (m > 0) parts.push(m + '分钟');
        parts.push(s + '秒');
        eta = parts.join('');
      }

      const percent = total > 0
        ? Math.min(100, Math.round((loaded / total) * 100))
        : (progress.percent || 0);

      if (progressBar) {
        progressBar.style.width = percent + '%';
        progressBar.setAttribute('aria-valuenow', percent);
      }
      if (totalSizeSpan) totalSizeSpan.textContent = totalSizeMB + 'MB';
      if (etaSpan) etaSpan.textContent = eta;
      if (speedSpan) speedSpan.textContent = speed + ' MB/s';
      if (percentSpan) {
        percentSpan.textContent = total > 0 ? percent + '%' : (loaded / 1024 / 1024).toFixed(2) + ' MB';
      }
    } catch (error) {
      console.error('获取进度失败:', error);
      stopTracking(taskId, taskElement);
    }
  }, 1000);

  return intervalId;
}
// ==================== 历史记录 ====================

const STATUS_TEXT = {
  downloading: '下载中',
  completed: '下载完成',
  failed: '下载失败',
  cancelled: '已取消',
  not_found: '未找到'
};

function buildTextP(iconClass, text) {
  const p = document.createElement('p');
  const icon = document.createElement('i');
  icon.className = iconClass;
  p.appendChild(icon);
  p.appendChild(document.createTextNode(' ' + text));
  return p;
}

async function loadHistory() {
  if (!historyList) return;

  try {
    const response = await fetch('/history', { headers: authHeaders() });
    if (!response.ok) throw new Error('获取历史记录失败');

    const history = await response.json();

    if (!Array.isArray(history) || history.length === 0) {
      historyList.innerHTML = '<div class="empty-history"><i class="bi bi-inbox"></i><p>暂无下载记录</p></div>';
      return;
    }

    historyList.innerHTML = '';
    const fragment = document.createDocumentFragment();

    history.forEach(function (item) {
      const element = document.createElement('div');
      element.className = 'history-item';

      const info = document.createElement('div');
      info.className = 'history-info';

      const nameP = document.createElement('p');
      nameP.className = 'filename';
      const nameIcon = document.createElement('i');
      nameIcon.className = 'bi bi-file-earmark';
      nameP.appendChild(nameIcon);
      nameP.appendChild(document.createTextNode(' ' + (item.filename || '')));
      info.appendChild(nameP);

      info.appendChild(buildTextP('bi bi-hdd', '文件大小：' + (item.size || '0.00') + 'MB'));
      info.appendChild(buildTextP('bi bi-clock-history', '时间：' + new Date(item.timestamp).toLocaleString()));
      info.appendChild(buildTextP('bi bi-link-45deg', '原地址：' + (item.url || '')));

      const statusP = document.createElement('p');
      statusP.className = 'status ' + item.status;
      const statusIcon = document.createElement('i');
      statusIcon.className = 'bi ' + (item.status === 'completed' ? 'bi-check-circle'
        : item.status === 'failed' ? 'bi-x-circle' : 'bi-arrow-repeat');
      statusP.appendChild(statusIcon);
      statusP.appendChild(document.createTextNode(' ' + (STATUS_TEXT[item.status] || item.status)));
      info.appendChild(statusP);

      const actions = document.createElement('div');
      actions.className = 'history-actions';

      if (item.status === 'completed') {
        const link = document.createElement('a');
        link.className = 'download-link';
        link.href = '/download-file/' + encodeURIComponent(item.filename);
        const icon = document.createElement('i');
        icon.className = 'bi bi-download';
        link.appendChild(icon);
        link.appendChild(document.createTextNode(' 下载到本地'));
        actions.appendChild(link);
      }

      const deleteBtn = document.createElement('button');
      deleteBtn.className = 'delete-btn';
      deleteBtn.dataset.id = item.id;
      const trash = document.createElement('i');
      trash.className = 'bi bi-trash';
      deleteBtn.appendChild(trash);
      deleteBtn.appendChild(document.createTextNode(' 删除文件'));
      actions.appendChild(deleteBtn);

      element.appendChild(info);
      element.appendChild(actions);
      fragment.appendChild(element);
    });

    historyList.appendChild(fragment);
  } catch (error) {
    console.error('加载历史记录失败:', error);
    showToast('加载历史记录失败', 'error');
  }
}

// 事件委托：历史记录区只绑定一次
if (historyList) {
  historyList.addEventListener('click', function (event) {
    const deleteBtn = event.target.closest('.delete-btn');
    if (!deleteBtn) return;

    const taskId = deleteBtn.dataset.id;
    const modalEl = document.getElementById('deleteModal');
    if (!modalEl) {
      performDelete(taskId);
      return;
    }

    const modal = bootstrap.Modal.getOrCreateInstance(modalEl);
    const confirmBtn = document.getElementById('deleteModalConfirm');
    if (confirmBtn) {
      const fresh = confirmBtn.cloneNode(true);
      confirmBtn.parentNode.replaceChild(fresh, confirmBtn);
      fresh.addEventListener('click', function () {
        modal.hide();
        performDelete(taskId);
      });
    }
    modal.show();
  });
}

async function performDelete(taskId) {
  try {
    const response = await fetch('/delete-record/' + encodeURIComponent(taskId), {
      method: 'DELETE',
      headers: authHeaders()
    });
    if (!response.ok) throw new Error(await parseError(response, '删除失败'));

    loadHistory();
    showToast('删除成功', 'success');
  } catch (error) {
    console.error('删除失败:', error);
    showToast('删除失败：' + error.message, 'error');
  }
}
// ==================== 系统监控 ====================

let systemMonitorInterval = null;

function initSystemMonitor() {
  loadSystemStatus();
  systemMonitorInterval = setInterval(loadSystemStatus, 5000);
}

async function loadSystemStatus() {
  try {
    const response = await fetch('/api/monitor/system');
    if (!response.ok) throw new Error('获取系统状态失败');
    updateSystemStatusUI(await response.json());
  } catch (error) {
    console.error('加载系统状态失败:', error);
    updateSystemStatusError();
  }
}

function updateSystemStatusUI(status) {
  const cpuUsage = document.getElementById('cpu-usage');
  if (cpuUsage) {
    cpuUsage.innerHTML = status.cpu_usage.toFixed(1) + '% <small class="text-muted">(' + status.cpu_cores + '核)</small>';
    cpuUsage.className = 'fw-bold ' + getUsageColorClass(status.cpu_usage);
  }

  const memoryUsage = document.getElementById('memory-usage');
  if (memoryUsage) {
    memoryUsage.innerHTML = status.memory_usage.toFixed(1) + '% <small class="text-muted">('
      + (status.memory_total / 1024 / 1024 / 1024).toFixed(1) + 'GB)</small>';
    memoryUsage.className = 'fw-bold ' + getUsageColorClass(status.memory_usage);
  }

  const diskUsage = document.getElementById('disk-usage');
  if (diskUsage) {
    diskUsage.innerHTML = status.disk_usage.toFixed(1) + '% <small class="text-muted">('
      + (status.disk_total / 1024 / 1024 / 1024).toFixed(1) + 'GB)</small>';
    diskUsage.className = 'fw-bold ' + getUsageColorClass(status.disk_usage);
  }

  setText('active-tasks', status.active_tasks);
  setText('hostname', status.hostname || '--');
  setText('app-uptime', formatUptime(status.app_uptime));
  setText('goroutines', status.goroutines);
  setText('total-tasks', status.total_tasks);

  updateLocationInfo(status.location);
}

function updateSystemStatusError() {
  ['cpu-usage', 'memory-usage', 'disk-usage', 'active-tasks',
    'hostname', 'app-uptime', 'goroutines', 'total-tasks'].forEach(function (id) {
    const element = document.getElementById(id);
    if (!element) return;
    element.textContent = '--';
    element.className = element.className.replace(/(^|\s)(high|medium|low)(\s|$)/g, ' ');
  });
}

function getUsageColorClass(usage) {
  if (usage >= 80) return 'high';
  if (usage >= 60) return 'medium';
  return 'low';
}

function formatUptime(seconds) {
  if (!seconds || seconds < 0) return '--';
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return days + '天' + hours + '时';
  if (hours > 0) return hours + '时' + minutes + '分';
  return minutes + '分钟';
}

function updateLocationInfo(location) {
  const footerLocation = document.getElementById('footer-location');
  if (!footerLocation) return;

  if (!location) {
    footerLocation.style.display = 'none';
    return;
  }

  const text = getLocationString(location);
  if (text) {
    footerLocation.textContent = ' · ' + getCountryFlag(location.countryCode) + ' ' + text;
    footerLocation.style.display = 'inline';
  } else {
    footerLocation.style.display = 'none';
  }
}


// 国家/地区旗帜：用区域指示符号码点生成，避免源码里出现生僻字符
function getCountryFlag(countryCode) {
  if (!countryCode) return GLOBE;
  const code = String(countryCode).toUpperCase();
  if (!/^[A-Z]{2}$/.test(code)) return GLOBE;
  const base = 0x1F1E6;
  return String.fromCodePoint(
    base + (code.charCodeAt(0) - 65),
    base + (code.charCodeAt(1) - 65)
  );
}

const GLOBE = String.fromCodePoint(0x1F30D);
function getLocationString(location) {
  if (!location) return '';
  if (location.city && location.regionName && location.country) {
    return location.city + ', ' + location.regionName + ', ' + location.country;
  }
  if (location.city && location.country) {
    return location.city + ', ' + location.country;
  }
  return location.country || '';
}

// 页面卸载时清理定时器
window.addEventListener('beforeunload', function () {
  if (systemMonitorInterval) clearInterval(systemMonitorInterval);
  activeTasks.forEach(function (task) { clearInterval(task.intervalId); });
  activeTasks.clear();
});