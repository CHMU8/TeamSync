<script setup lang="ts" generic="T extends string">
const props = defineProps<{
  modelValue: T
  label: string
  options: readonly { value: T; label: string; disabled?: boolean }[]
}>()
const emit = defineEmits<{ 'update:modelValue': [value: T] }>()
function navigate(event: KeyboardEvent, index: number) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  const enabled = props.options
    .map((option, position) => ({ ...option, position }))
    .filter((option) => !option.disabled)
  if (!enabled.length) return
  event.preventDefault()
  const current = enabled.findIndex((option) => option.position === index)
  const target =
    event.key === 'Home'
      ? enabled[0]
      : event.key === 'End'
        ? enabled.at(-1)
        : enabled[(current + (event.key === 'ArrowRight' ? 1 : -1) + enabled.length) % enabled.length]
  if (!target) return
  emit('update:modelValue', target.value)
  const group = (event.currentTarget as HTMLElement).parentElement
  group?.querySelectorAll<HTMLButtonElement>('button')[target.position]?.focus()
}
</script>

<template>
  <div class="segmented-control" role="group" :aria-label="label">
    <button
      v-for="(option, index) in options"
      :key="option.value"
      type="button"
      :class="{ 'is-active': modelValue === option.value }"
      :aria-pressed="modelValue === option.value"
      :disabled="option.disabled"
      @click="emit('update:modelValue', option.value)"
      @keydown="navigate($event, index)"
    >
      {{ option.label }}
    </button>
  </div>
</template>
