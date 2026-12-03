import type { User, PublicConfig, VerifyScene, VisitorLocation } from '@/types'

// 统一的后端请求封装

const TOKEN_KEY = 'down_token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(token: string): void {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token)
  } else {
    localStorage.removeItem(TOKEN_KEY)
  }
}

export class ApiError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers || {})
  const token = getToken()
  if (token) {
    headers.set('Authorization', 'Bearer ' + token)
  }
  if (options.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const resp = await fetch(path, { ...options, headers })

  if (resp.status === 204) {
    return undefined as T
  }

  const text = await resp.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = { error: text }
    }
  }

  if (!resp.ok) {
    throw new ApiError(data?.error || '请求失败', resp.status)
  }
  return data as T
}

export const api = {
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: 'POST', body: body ? JSON.stringify(body) : undefined }),
  put: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: 'PUT', body: body ? JSON.stringify(body) : undefined }),
  patch: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: 'PATCH', body: body ? JSON.stringify(body) : undefined }),
  del: <T>(path: string) => request<T>(path, { method: 'DELETE' })
}

export const authApi = {
  sendCode: (email: string, scene: VerifyScene) =>
    api.post<{ message: string }>('/api/auth/send-code', { email, scene }),
  register: (email: string, code: string, password: string, username?: string) =>
    api.post<{ is_admin: boolean }>('/api/auth/register', { email, code, password, username }),
  login: (payload: { email: string; password?: string; code?: string }) =>
    api.post<{ token: string; user: User }>('/api/auth/login', payload),
  resetPassword: (email: string, code: string, password: string) =>
    api.post('/api/auth/reset-password', { email, code, password }),
  changePassword: (payload: { old_password?: string; new_password: string; code?: string }) =>
    api.post('/api/auth/change-password', payload),
  changeEmail: (payload: { new_email: string; code: string; password?: string }) =>
    api.post('/api/auth/change-email', payload),
  config: () => api.get<PublicConfig>('/api/auth/config')
}

export const monitorApi = {
  visitorLocation: () => api.get<VisitorLocation>('/api/monitor/visitor')
}
