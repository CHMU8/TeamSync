<script setup lang="ts">
import { computed } from 'vue'
import { statusPresentation } from './status-presentation'
import type { StatusKind } from './status-presentation'
const props = withDefaults(
  defineProps<{
    kind: StatusKind
    value: string | number
    label?: string
    size?: 'small' | 'default' | 'large'
  }>(),
  { size: 'default' },
)
const presentation = computed(() => statusPresentation(props.kind, props.value))
</script>
<template>
  <span
    class="status-badge"
    :class="[`status-badge--${kind}`, `status-badge--${size}`]"
    :data-kind="kind"
    :data-value="value"
    :style="presentation.style"
    >{{ label || presentation.label }}</span
  >
</template>
