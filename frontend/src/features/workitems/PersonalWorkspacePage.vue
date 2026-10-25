<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { notificationChannel, personalPath, personalView } from '../../shared/workspace-navigation'
import type { PersonalView } from '../../shared/workspace-navigation'
import MyWorkPage from './MyWorkPage.vue'
import InboxPage from '../inbox/InboxPage.vue'
import type { InboxCounts } from '../inbox/api'
import { getInboxCounts } from '../inbox/api'

const route = useRoute()
const router = useRouter()
const counts = ref<InboxCounts | null>(null)
const workCount = ref<number | null>(null)
let countsVersion = 0
async function refreshCounts() {
  const current = ++countsVersion
  try {
    const result = await getInboxCounts()
    if (current === countsVersion) counts.value = result
  } catch {
    /* Preserve the last confirmed summary; each view reports its own load failures. */
  }
}
onMounted(() => {
  void refreshCounts()
  globalThis.addEventListener('teamsync:inbox-changed', refreshCounts)
})
onUnmounted(() => {
  countsVersion++
  globalThis.removeEventListener('teamsync:inbox-changed', refreshCounts)
})
const rememberedViews: Partial<Record<PersonalView, string>> = {}
watch(
  () => route.fullPath,
  () => {
    const view = personalView(route.query.tab)
    rememberedViews[view] = personalPath(view, route.query)
  },
  { immediate: true },
)
const tab = computed({
  get: () => personalView(route.query.tab),
  set: (value: PersonalView) => {
    void router.push(rememberedViews[value] || personalPath(value))
  },
})
const channels = computed(() => notificationChannel(route.query.channel))
const tabs = computed(() => [
  { value: 'work' as const, label: `工作项${workCount.value === null ? '' : ` · ${workCount.value}`}` },
  {
    value: 'todos' as const,
    label: `资料待办${counts.value === null ? '' : ` · ${counts.value.openTodos}`}`,
  },
  {
    value: 'updates' as const,
    label: `通知${counts.value === null ? '' : ` · ${counts.value.unreadNotifications + counts.value.unreadWorkNotifications + counts.value.unreadScheduleNotifications + (counts.value.unreadProjectNotifications || 0)}`}`,
  },
])
</script>

<template>
  <section class="personal-workspace">
    <div class="page-heading">
      <div>
        <span class="eyebrow">MY WORKSPACE</span>
        <h1>我的工作</h1>
        <p class="muted">在这里跟进工作、确认资料和阅读消息。需要执行或验收的工作与通知分别处理。</p>
        <p class="field-help">导航角标统计未读消息与资料待办；各标签分别显示自己的数量。</p>
      </div>
    </div>
    <SegmentedControl v-model="tab" label="个人工作视图" :options="tabs" class="section-tabs" />
    <MyWorkPage v-if="tab === 'work'" embedded @count="workCount = $event" />
    <InboxPage
      v-else
      :section="tab === 'todos' ? 'todos' : 'updates'"
      :channel="channels"
      embedded
      @counts="counts = $event"
    />
  </section>
</template>
