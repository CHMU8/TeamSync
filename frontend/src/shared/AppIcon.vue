<script setup lang="ts">
defineProps<{ name: 'projects' | 'portfolio' | 'tasks' | 'inbox' | 'users' }>()
</script>

<template>
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <template v-if="name === 'projects'">
      <path d="M3.5 7.5h6l2 2h9v9.2a1.8 1.8 0 0 1-1.8 1.8H5.3a1.8 1.8 0 0 1-1.8-1.8z" />
      <path d="M3.5 7.5V5.3a1.8 1.8 0 0 1 1.8-1.8h4.4l2 2h6a1.8 1.8 0 0 1 1.8 1.8v2.2" />
    </template>
    <template v-else-if="name === 'portfolio'">
      <rect x="3.5" y="3.5" width="7" height="7" rx="1.5" />
      <rect x="13.5" y="3.5" width="7" height="7" rx="1.5" />
      <rect x="3.5" y="13.5" width="7" height="7" rx="1.5" />
      <rect x="13.5" y="13.5" width="7" height="7" rx="1.5" />
    </template>
    <template v-else-if="name === 'tasks'">
      <path d="m4 6.2 1.6 1.6L8 5.3M11 6.7h9M4 13.2l1.6 1.6L8 12.3M11 13.7h9M4 20h4M11 20h9" />
    </template>
    <template v-else-if="name === 'inbox'">
      <path d="M4.5 5.5h15l2 12.8a2 2 0 0 1-2 2.2H4.5a2 2 0 0 1-2-2.2z" />
      <path d="M3.2 15h5.2l1.8 2.4h3.6l1.8-2.4h5.2" />
      <path d="M12 4v7m-2.7-2.7L12 11l2.7-2.7" />
    </template>
    <template v-else>
      <circle cx="9" cy="8" r="3" />
      <path d="M3.7 20v-1.3A4.7 4.7 0 0 1 8.4 14h1.2a4.7 4.7 0 0 1 4.7 4.7V20z" />
      <path d="M17 5.1a3 3 0 0 1 0 5.8M16.2 14.1a4.7 4.7 0 0 1 4.1 4.7V20h-3.2" />
    </template>
  </svg>
</template>
