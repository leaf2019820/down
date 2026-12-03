import { defineStore } from 'pinia'
import { api, setToken, getToken } from '@/api/client'
import type { User } from '@/types'

export const useUserStore = defineStore('user', {
  state: () => ({
    user: null as User | null,
    loaded: false
  }),
  getters: {
    isLoggedIn: (s) => !!s.user,
    isAdmin: (s) => !!s.user?.is_admin,
    displayName: (s) => s.user?.username || s.user?.email || ''
  },
  actions: {
    async fetchMe() {
      this.loaded = true
      if (!getToken()) {
        this.user = null
        return
      }
      try {
        const data = await api.get<{ user: User }>('/api/auth/check')
        this.user = data.user
      } catch {
        this.user = null
        setToken('')
      }
    },
    setSession(token: string, user: User) {
      setToken(token)
      this.user = user
      this.loaded = true
    },
    async login(email: string, password: string) {
      const data = await api.post<{ token: string; user: User }>('/api/auth/login', { email, password })
      this.setSession(data.token, data.user)
      return data
    },
    async register(email: string, code: string, password: string) {
      return api.post('/api/auth/register', { email, code, password })
    },
    async sendCode(email: string, scene = 'register') {
      return api.post<{ message: string }>('/api/auth/send-code', { email, scene })
    },
    logout() {
      setToken('')
      this.user = null
    }
  }
})
