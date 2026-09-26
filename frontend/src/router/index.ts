import { createRouter, createWebHistory } from 'vue-router'
import type { Pinia } from 'pinia'
import { useAuthStore } from '../features/auth/store'

export function createAppRouter(pinia: Pinia) {
  const router = createRouter({
    history: createWebHistory(),
    routes: [
      {
        path: '/login',
        name: 'login',
        component: () => import('../features/auth/LoginPage.vue'),
        meta: { public: true, title: '登录' },
      },
      {
        path: '/',
        component: () => import('../layouts/AppShell.vue'),
        children: [
          { path: '', redirect: '/projects' },
          {
            path: 'projects',
            name: 'projects',
            component: () => import('../features/projects/ProjectsPage.vue'),
            meta: { title: '项目空间' },
          },
          {
            path: 'projects/:id',
            name: 'project-detail',
            component: () => import('../features/projects/ProjectDetailPage.vue'),
            meta: { title: '项目概览' },
          },
          {
            path: 'projects/:id/documents',
            name: 'project-documents',
            component: () => import('../features/documents/DocumentsPage.vue'),
            meta: { title: '资料中心' },
          },
          {
            path: 'projects/:id/documents/:documentId',
            name: 'document-detail',
            component: () => import('../features/documents/DocumentDetailPage.vue'),
            meta: { title: '资料详情' },
          },
          {
            path: 'projects/:id/documents/:documentId/versions/:versionId',
            name: 'document-version',
            component: () => import('../features/documents/DocumentDetailPage.vue'),
            meta: { title: '固定版本' },
          },
          {
            path: 'inbox',
            name: 'inbox',
            component: () => import('../features/inbox/InboxPage.vue'),
            meta: { title: '通知与待办' },
          },
          {
            path: 'users',
            name: 'users',
            component: () => import('../features/accounts/UsersPage.vue'),
            meta: { title: '成员账号', platformAdmin: true },
          },
          {
            path: 'settings/password',
            name: 'change-password',
            component: () => import('../features/accounts/PasswordPage.vue'),
            meta: { title: '修改密码' },
          },
        ],
      },
      { path: '/:pathMatch(.*)*', redirect: '/projects' },
    ],
  })
  router.beforeEach(async (to) => {
    const auth = useAuthStore(pinia)
    if (to.meta.public) return true
    try {
      await auth.refresh()
    } catch {
      return { name: 'login', query: { unavailable: '1' } }
    }
    if (!auth.user) return { name: 'login' }
    if (to.meta.platformAdmin && !auth.user.platformAdmin) return { name: 'projects' }
    return true
  })
  router.afterEach((to) => {
    document.title = `${String(to.meta.title || '项目协作')} · 合拍 TeamSync`
  })
  return router
}
