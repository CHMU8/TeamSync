<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import { ElButton, ElDropdown, ElDropdownItem, ElDropdownMenu } from 'element-plus'

import type { IconName, MenuAction } from './icons'

const props = withDefaults(
  defineProps<{
    label: string
    actions?: readonly MenuAction[]
    icon?: IconName
    text?: boolean
    disabled?: boolean
  }>(),
  { actions: () => [], icon: 'more' },
)
const emit = defineEmits<{ select: [key: string] }>()
function select(value: unknown) {
  const action = props.actions.find((item) => item.key === value)
  if (action && !props.disabled && !action.disabled) emit('select', action.key)
}
</script>

<template>
  <ElDropdown trigger="click" placement="bottom-end" :disabled="disabled" @command="select">
    <ElButton
      class="action-menu-trigger"
      :class="{ 'icon-button': !text }"
      :disabled="disabled"
      :aria-label="label"
      :title="text ? undefined : label"
    >
      <AppIcon :name="icon" />
      <span v-if="text">{{ label }}</span>
      <AppIcon v-if="text" name="down" class="menu-chevron" />
    </ElButton>
    <template #dropdown>
      <ElDropdownMenu class="action-menu" :aria-label="label">
        <ElDropdownItem
          v-for="action in actions"
          :key="action.key"
          :command="action.key"
          :disabled="action.disabled"
          :divided="action.divided"
          :class="{ 'is-danger': action.danger }"
        >
          <AppIcon v-if="action.icon" :name="action.icon" />{{ action.label }}
        </ElDropdownItem>
        <slot name="extra" />
      </ElDropdownMenu>
    </template>
  </ElDropdown>
</template>
