import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ElFormItem, ElSelect } from 'element-plus'
import WorkEditor from './WorkEditor.vue'
import { emptyWorkInput } from './api'
import { canAssignMember, creationTypes, taskFromParent, workStatuses } from './workflow'
import type { ProjectMember } from '../projects/api'
import type { WorkSummary } from './api'

vi.mock('../../shared/RichTextEditor.vue', () => ({
  default: {
    props: ['modelValue'],
    template: '<textarea :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  },
}))
vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))

const member = (id: string, role: string): ProjectMember => ({
  id,
  username: id,
  displayName: id,
  roles: [role],
  enabled: true,
})
const people = [
  member('product', 'PRODUCT'),
  member('developer', 'DEVELOPMENT'),
  member('tester', 'TEST'),
  member('manager', 'MANAGER'),
]
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
const props = () => ({
  initial: emptyWorkInput(),
  members: people,
  projectMembers: people,
  allowedTypes: creationTypes(['DEVELOPMENT']),
  subsystems: [],
  parents: [],
  busy: false,
  mode: 'create' as const,
})

describe('工作项创建流程', () => {
  it('已关闭历史 BUG 必须补齐真实证据后才能创建', async () => {
    const initial = {
      ...emptyWorkInput('BUG'),
      status: 'CLOSED',
      title: '历史问题',
      environment: '历史环境',
      stepsToReproduce: '操作',
      expectedResult: '正常',
      actualResult: '异常',
    }
    const wrapper = mount(WorkEditor, { props: { ...props(), initial, currentUserId: 'tester' } })
    wrappers.push(wrapper)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('真实修复说明')
    await wrapper.setProps({
      initial: {
        ...initial,
        fixSummary: '历史修复',
        fixVersion: 'build-42',
        verificationNote: '历史回归记录',
      },
    })
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      status: 'CLOSED',
      fixSummary: '历史修复',
      fixVersion: 'build-42',
      verificationNote: '历史回归记录',
    })
  })

  it('普通成员只能创建任务或 BUG，指派人选遵守专业角色', () => {
    expect(creationTypes(['TEST'])).toEqual(['TASK', 'BUG'])
    expect(creationTypes(['PRODUCT'])).toContain('REQUIREMENT')
    expect(people.filter((p) => canAssignMember('BUG', 'owner', p)).map((p) => p.id)).toEqual([
      'developer',
      'manager',
    ])
    expect(people.filter((p) => canAssignMember('BUG', 'reviewer', p)).map((p) => p.id)).toEqual([
      'tester',
      'manager',
    ])
    expect(people.filter((p) => canAssignMember('REQUIREMENT', 'reviewer', p)).map((p) => p.id)).toEqual([
      'product',
      'manager',
    ])
  })
  it.each(['PRODUCT', 'DESIGN'])('让 %s 报告 BUG 时提前说明分派权限，保留本人回归', async (role) => {
    const actor = member('reporter', role)
    const initial = {
      ...emptyWorkInput('BUG'),
      title: '报告发现的问题',
      environment: '浏览器',
      stepsToReproduce: '提交表单',
      expectedResult: '保存成功',
      actualResult: '出现错误',
    }
    const wrapper = mount(WorkEditor, {
      props: {
        ...props(),
        initial,
        currentUserId: actor.id,
        roles: [role],
        members: [...people, actor],
        projectMembers: [...people, actor],
      },
    })
    wrappers.push(wrapper)
    const fields = wrapper.findAllComponents(ElFormItem)
    for (const label of ['主负责人', '回归验证人'])
      expect(
        fields
          .find((field) => field.props('label') === label)!
          .getComponent(ElSelect)
          .props('disabled'),
      ).toBe(true)
    expect(wrapper.text()).toContain('当前角色可报告 BUG')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({ ownerId: null, reviewerId: actor.id })
    await wrapper.setProps({ roles: ['MANAGER'] })
    expect(
      fields
        .find((field) => field.props('label') === '主负责人')!
        .getComponent(ElSelect)
        .props('disabled'),
    ).toBe(false)
  })
  it('受限子系统拆分任务在重新带入表单后仍保存正确归属和父项', async () => {
    const parent: WorkSummary = {
      id: 'parent',
      projectId: 'project',
      subsystemId: 'restricted',
      itemKey: 'P-1',
      type: 'REQUIREMENT',
      title: '预约需求',
      status: 'CONFIRMED',
      priority: 1,
      ownerId: 'product',
      reviewerId: null,
      parentId: null,
      severity: null,
      blocked: false,
      targetDate: '2026-10-10',
      targetVersion: 'v2',
      revision: 0,
      updatedAt: '',
    }
    const wrapper = mount(WorkEditor, { props: props() })
    wrappers.push(wrapper)
    await wrapper.setProps({
      initial: { ...taskFromParent(parent), title: '开发预约入口', description: '按需求完成入口' },
    })
    await wrapper.find('form').trigger('submit')
    expect(wrapper.emitted('scopeChanged')).toBeUndefined()
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      parentId: 'parent',
      subsystemId: 'restricted',
      priority: 1,
      targetVersion: 'v2',
      targetDate: '2026-10-10',
    })
  })
  it('必填说明缺失时留在表单并说明问题，提交中不重复创建', async () => {
    const wrapper = mount(WorkEditor, {
      props: { ...props(), initial: { ...emptyWorkInput(), title: '任务' } },
    })
    wrappers.push(wrapper)
    await wrapper.find('form').trigger('submit')
    expect(wrapper.text()).toContain('请填写工作项说明')
    expect(wrapper.emitted('submit')).toBeUndefined()
    await wrapper.setProps({
      initial: { ...emptyWorkInput(), title: '任务', description: '说明' },
      busy: true,
    })
    await wrapper.find('form').trigger('submit')
    expect(wrapper.emitted('submit')).toBeUndefined()
  })
  it('按类型提供有效状态，避免出现任务筛选为修复中的死路', () => {
    expect(workStatuses('TASK')).not.toContain('FIXING')
    expect(workStatuses('BUG')).not.toContain('IN_ACCEPTANCE')
    expect(workStatuses('')).toContain('FIXING')
  })
  it('新增需求无需填写或显示验收标准', async () => {
    const wrapper = mount(WorkEditor, {
      props: {
        ...props(),
        allowedTypes: creationTypes(['PRODUCT']),
        initial: { ...emptyWorkInput('REQUIREMENT'), title: '新需求', description: '需求内容' },
      },
    })
    wrappers.push(wrapper)
    expect(wrapper.text()).not.toContain('验收标准')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      type: 'REQUIREMENT',
      acceptanceCriteria: '',
      title: '新需求',
    })
  })
  it('BUG 复现字段紧接标题，省略描述和排期字段并默认本人验证', async () => {
    const initial = {
      ...emptyWorkInput('BUG'),
      title: '错误反馈',
      environment: '浏览器',
      stepsToReproduce: '操作步骤',
      expectedResult: '预期',
      actualResult: '实际',
      estimatedHours: 5,
      targetDate: '2026-10-10',
      fixSummary: '历史修复说明',
      fixVersion: 'v1',
      verificationNote: '历史回归通过',
    }
    const wrapper = mount(WorkEditor, { props: { ...props(), initial, currentUserId: 'developer' } })
    wrappers.push(wrapper)
    const fields = wrapper.findAllComponents(ElFormItem)
    const labels = fields.map((field) => field.props('label'))
    const title = labels.indexOf('标题')
    expect(labels.slice(title + 1, title + 4)).toEqual(['复现步骤', '预期结果', '实际结果'])
    for (const removed of ['描述', '验收标准', '估算工时', '目标日期']) expect(labels).not.toContain(removed)
    const reviewer = fields.find((field) => field.props('label') === '回归验证人')!.getComponent(ElSelect)
    expect(reviewer.props('modelValue')).toBe('developer')
    const status = fields.find((field) => field.props('label') === '状态')!.getComponent(ElSelect)
    expect(workStatuses('BUG')).toEqual(['NEW', 'FIXING', 'VERIFYING', 'READY_TO_DEPLOY', 'CLOSED'])
    status.vm.$emit('update:modelValue', 'READY_TO_DEPLOY')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      type: 'BUG',
      status: 'READY_TO_DEPLOY',
      reviewerId: 'developer',
      description: '',
      estimatedHours: null,
      targetDate: null,
    })
  })
  it('子系统入口中的任务固定归属，更多设置也不能切换子系统', async () => {
    const wrapper = mount(WorkEditor, {
      props: {
        ...props(),
        fixedSubsystemId: 'current-subsystem',
        initial: {
          ...emptyWorkInput('TASK', 'current-subsystem'),
          title: '子系统任务',
          description: '实现功能',
        },
      },
    })
    wrappers.push(wrapper)
    await wrapper.get('.work-more-toggle').trigger('click')
    const scope = wrapper
      .findAllComponents(ElFormItem)
      .find((field) => field.props('label') === '子系统')!
      .getComponent(ElSelect)
    expect(scope.props('disabled')).toBe(true)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      subsystemId: 'current-subsystem',
      type: 'TASK',
    })
  })
  it('BUG 必要信息可见，折叠更多设置后仍保留已填写的低频字段', async () => {
    const wrapper = mount(WorkEditor, {
      props: {
        ...props(),
        currentUserId: 'tester',
        initial: {
          ...emptyWorkInput('BUG'),
          title: '问题',
          environment: '浏览器',
          stepsToReproduce: '步骤',
          expectedResult: '预期',
          actualResult: '实际',
        },
      },
    })
    wrappers.push(wrapper)
    const fields = () => wrapper.findAllComponents(ElFormItem)
    expect(fields().map((field) => field.props('label'))).toContain('发现环境')
    expect(fields().map((field) => field.props('label'))).toContain('状态')
    expect(fields().map((field) => field.props('label'))).not.toContain('发生频率')
    await wrapper.get('.work-more-toggle').trigger('click')
    await fields()
      .find((field) => field.props('label') === '发现版本')!
      .get('input')
      .setValue('v2')
    await fields()
      .find((field) => field.props('label') === '发生频率')!
      .get('input')
      .setValue('偶发')
    await wrapper.get('.work-more-toggle').trigger('click')
    expect(fields().map((field) => field.props('label'))).not.toContain('发生频率')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({
      detectedVersion: 'v2',
      frequency: '偶发',
      reviewerId: 'tester',
    })
  })
})
