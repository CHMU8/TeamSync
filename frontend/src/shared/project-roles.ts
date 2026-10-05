export const projectRoleOptions = [
  { code: 'PRODUCT', label: '产品', description: '创建和评审需求、发布原型与 UI 资料、验收需求。' },
  { code: 'DESIGN', label: 'UI 设计', description: '交付原型和 UI 资料、参与任务与计划协作。' },
  { code: 'DEVELOPMENT', label: '研发', description: '执行任务与修复 BUG、发布接口资料、参与计划协作。' },
  { code: 'TEST', label: '测试', description: '提交 BUG、回归验证与同角色代办、参与计划协作。' },
  {
    code: 'MANAGER',
    label: '项目经理',
    description: '维护本项目成员和子系统、推进工作、管理容量与发布排期及交付。',
  },
]
export const projectRoleLabel = (code: string) =>
  projectRoleOptions.find((role) => role.code === code)?.label || code
