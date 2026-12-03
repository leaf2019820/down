import { createRouter, createWebHistory } from 'vue-router'
import { useUserStore } from '@/stores/user'

const routes = [
  { path: '/', name: 'home', component: () => import('@/views/HomeView.vue') },
  { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue') },
  { path: '/register', name: 'register', component: () => import('@/views/RegisterView.vue') },
  { path: '/reset', name: 'reset', component: () => import('@/views/ResetView.vue') },
  { path: '/account', name: 'account', component: () => import('@/views/AccountView.vue'), meta: { auth: true } },
  { path: '/teams', name: 'teams', component: () => import('@/views/TeamsView.vue'), meta: { auth: true } },
  { path: '/trash', name: 'trash', component: () => import('@/views/TrashView.vue'), meta: { auth: true } },
  { path: '/stats', name: 'stats', component: () => import('@/views/StatsView.vue'), meta: { auth: true } },
  { path: '/files', name: 'files', component: () => import('@/views/FilesView.vue'), meta: { auth: true } },
  { path: '/shares', name: 'shares', component: () => import('@/views/SharesView.vue'), meta: { auth: true } },
  { path: '/admin', name: 'admin', component: () => import('@/views/AdminView.vue'), meta: { auth: true, admin: true } },
  { path: '/s/:token', name: 'share', component: () => import('@/views/ShareView.vue') },
  { path: '/about', name: 'about', component: () => import('@/views/AboutView.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/' }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  const user = useUserStore()
  if (!user.loaded) {
    await user.fetchMe()
  }
  if (to.meta.auth && !user.isLoggedIn) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.admin && !user.isAdmin) {
    return { path: '/' }
  }
  return true
})

export default router
