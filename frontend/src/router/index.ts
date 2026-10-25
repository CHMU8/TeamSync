import { createRouter, createWebHistory } from 'vue-router'
import type { RouterHistory } from 'vue-router'
import type { Pinia } from 'pinia'
import { useAuthStore } from '../features/auth/store'
import { legacyInboxPath, personalPath, projectPlanPath } from '../shared/workspace-navigation'

export function createAppRouter(pinia: Pinia, history: RouterHistory = createWebHistory()) {
  const router = createRouter({
    history,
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
            path: 'join/:code?',
            name: 'join-project',
            component: () => import('../features/projects/JoinProjectPage.vue'),
            meta: { title: '加入项目' },
          },
          {
            path: 'skills',
            name: 'skill-library',
            component: () => import('../features/skills/SkillsPage.vue'),
            meta: { title: 'Skill 库' },
          },
          {
            path: 'projects/:id/skills',
            name: 'project-skills',
            component: () => import('../features/skills/ProjectSkillsPage.vue'),
            meta: { title: '项目 Skill 配置' },
          },
          {
            path: 'projects/:id/code',
            name: 'project-code',
            component: () => import('../features/code/ProjectCodePage.vue'),
            meta: { title: '代码关联' },
          },
          {
            path: 'search',
            name: 'search',
            component: () => import('../features/search/SearchPage.vue'),
            meta: { title: '统一搜索' },
          },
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
            path: 'projects/:id/releases',
            name: 'project-releases',
            component: () => import('../features/releases/ReleasesPage.vue'),
            meta: { title: '交付版本' },
          },
          {
            path: 'projects/:id/releases/:releaseId',
            name: 'release-detail',
            component: () => import('../features/releases/ReleaseDetailPage.vue'),
            meta: { title: '发布清单' },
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
            component: () => import('../features/workitems/WorkLinkPage.vue'),
            meta: { title: '工作项详情' },
          },
          {
            path: 'tasks/:reference',
            name: 'work-item-short',
            component: () => import('../features/workitems/WorkLinkPage.vue'),
            meta: { title: '工单详情' },
          },
          {
            path: 'projects/:id/plan/timeline',
            name: 'project-gantt',
            component: () => import('../features/planning/ProjectGanttPage.vue'),
            meta: { title: '任务时间线' },
          },
          {
            path: 'projects/:id/plan/workload',
            name: 'project-schedule',
            component: () => import('../features/planning/SchedulePage.vue'),
            meta: { title: '人员负荷' },
          },
          {
            path: 'projects/:id/plan',
            redirect: (to) => ({
              path: projectPlanPath(String(to.params.id)),
              query: to.query,
              hash: to.hash,
            }),
          },
          {
            path: 'projects/:id/gantt',
            redirect: (to) => ({
              path: projectPlanPath(String(to.params.id)),
              query: to.query,
              hash: to.hash,
            }),
          },
          {
            path: 'projects/:id/schedule',
            redirect: (to) => ({
              path: projectPlanPath(String(to.params.id), 'workload'),
              query: to.query,
              hash: to.hash,
            }),
          },
          {
            path: 'projects/:id/board',
            name: 'project-board',
            component: () => import('../features/planning/TaskBoardPage.vue'),
            meta: { title: '工作看板' },
          },
          {
            path: 'my-work',
            name: 'personal-workspace',
            component: () => import('../features/workitems/PersonalWorkspacePage.vue'),
            meta: { title: '我的工作' },
          },
          { path: 'work-items/mine', redirect: (to) => personalPath('work', to.query) },
          { path: 'inbox', redirect: (to) => legacyInboxPath(to.query) },
          {
            path: 'users',
            name: 'users',
            component: () => import('../features/accounts/UsersPage.vue'),
            meta: { title: '成员账号', platformAdmin: true },
          },
          {
            path: 'settings/ai',
            name: 'ai-connections',
            component: () => import('../features/ai/AIConnectionsPage.vue'),
            meta: { title: 'MCP连接' },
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
