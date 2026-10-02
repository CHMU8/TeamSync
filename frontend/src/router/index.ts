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
        path: '/register',
        name: 'register',
        component: () => import('../features/auth/RegisterPage.vue'),
        meta: { public: true, title: '注册' },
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
            path: 'boards/projects',
            name: 'portfolio-board',
            component: () => import('../features/planning/PortfolioBoardPage.vue'),
            meta: { title: '项目优先级看板' },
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
            path: 'projects/:id/work-items',
            name: 'project-work-items',
            component: () => import('../features/workitems/WorkItemsPage.vue'),
            meta: { title: '需求、任务与 BUG' },
          },
          {
            path: 'projects/:id/subsystems/:subsystemId',
            name: 'subsystem-detail',
            component: () => import('../features/workitems/WorkItemsPage.vue'),
            meta: { title: '子系统' },
          },
          {
            path: 'projects/:id/work-items/:itemId',
            name: 'work-item-detail',
            component: () => import('../features/workitems/WorkDetailPage.vue'),
            meta: { title: '工作项详情' },
          },
          {
            path: 'projects/:id/gantt',
            name: 'project-gantt',
            component: () => import('../features/planning/ProjectGanttPage.vue'),
            meta: { title: '项目甘特计划' },
          },
          {
            path: 'projects/:id/schedule',
            name: 'project-schedule',
            component: () => import('../features/planning/SchedulePage.vue'),
            meta: { title: '人员工时与容量' },
          },
          {
            path: 'projects/:id/board',
            name: 'project-board',
            component: () => import('../features/planning/TaskBoardPage.vue'),
            meta: { title: '任务状态看板' },
          },
          {
            path: 'work-items/mine',
            name: 'my-work-items',
            component: () => import('../features/workitems/MyWorkPage.vue'),
            meta: { title: '我的工作项' },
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
      return { name: 'login', query: { unavailable: '1', redirect: to.fullPath } }
    }
    if (!auth.user) return { name: 'login', query: { redirect: to.fullPath } }
    if (to.meta.platformAdmin && !auth.user.platformAdmin) return { name: 'projects' }
    return true
  })
  router.afterEach((to) => {
    document.title = `${String(to.meta.title || '项目协作')} · 合拍 TeamSync`
  })
  return router
}
