<script setup lang="ts">
import { iconPaths } from './icons'
import type { IconName } from './icons'
defineProps<{ name: IconName }>()
</script>

<template>
  <svg
    class="app-icon"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path
      v-for="(path, index) in iconPaths[name]"
      :key="index"
      :d="path"
      :stroke-width="name === 'more' ? 4 : undefined"
    />
  </svg>
</template>
