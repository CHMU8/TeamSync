import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElDropdown } from 'element-plus'
import SegmentedControl from './SegmentedControl.vue'
import ActionMenu from './ActionMenu.vue'

const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
})

describe('视图分段切换', () => {
  const options = [
    { value: 'published', label: '正式内容' },
    { value: 'draft', label: '编辑草稿', disabled: true },
    { value: 'history', label: '版本历史' },
  ]
  it('鼠标切换只发出所选视图，禁用的视图不可点击', async () => {
    const wrapper = mount(SegmentedControl, {
      props: { modelValue: 'published', label: '资料视图', options },
    })
    wrappers.push(wrapper)
    expect(wrapper.get('div').attributes('aria-label')).toBe('资料视图')
    expect(wrapper.findAll('button')[0]!.attributes('aria-pressed')).toBe('true')
    ;(wrapper.findAll('button')[1]!.element as HTMLButtonElement).click()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await wrapper.findAll('button')[2]!.trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([['history']])
  })

  it('左右键跳过禁用视图并移动焦点，Home 和 End 可定位两端', async () => {
    const wrapper = mount(SegmentedControl, {
      props: { modelValue: 'published', label: '资料视图', options },
      attachTo: document.body,
    })
    wrappers.push(wrapper)
    const buttons = wrapper.findAll('button')
    await buttons[0]!.trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')).toEqual([['history']])
    expect(document.activeElement).toBe(buttons[2]!.element)
    await buttons[2]!.trigger('keydown', { key: 'ArrowRight' })
    expect(document.activeElement).toBe(buttons[0]!.element)
    await buttons[0]!.trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(buttons[2]!.element)
    await buttons[2]!.trigger('keydown', { key: 'Home' })
    expect(document.activeElement).toBe(buttons[0]!.element)
  })
})

describe('上下文操作菜单', () => {
  it('保留可访问的按钮名称，并仅执行当前可用操作', async () => {
    const wrapper = mount(ActionMenu, {
      props: {
        label: '任务操作',
        actions: [
          { key: 'properties', label: '任务属性' },
          { key: 'delete', label: '删除任务', disabled: true, danger: true },
        ],
      },
    })
    wrappers.push(wrapper)
    expect(wrapper.get('button').attributes('aria-label')).toBe('任务操作')
    const dropdown = wrapper.getComponent(ElDropdown)
    dropdown.vm.$emit('command', 'delete')
    dropdown.vm.$emit('command', 'unknown')
    dropdown.vm.$emit('command', 'properties')
    await flushPromises()
    expect(wrapper.emitted('select')).toEqual([['properties']])
  })

  it('整个菜单禁用时不执行操作', async () => {
    const wrapper = mount(ActionMenu, {
      props: { label: '任务操作', disabled: true, actions: [{ key: 'edit', label: '编辑' }] },
    })
    wrappers.push(wrapper)
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
    wrapper.getComponent(ElDropdown).vm.$emit('command', 'edit')
    await flushPromises()
    expect(wrapper.emitted('select')).toBeUndefined()
  })
})
