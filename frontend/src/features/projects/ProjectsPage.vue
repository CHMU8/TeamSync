<script setup lang="ts">
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import { computed, onMounted, ref } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDropdownItem,
  ElEmpty,
  ElInput,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { listProjectTree, priorityLabel, projectStatusLabel, projectStatusType } from './api'
import type { Project } from './api'
import EntityDeleteButton from './EntityDeleteButton.vue'

const auth = useAuthStore()
const projects = ref<Project[]>([])
const query = ref('')
const status = ref('OPEN')
const busy = ref(true)
const error = ref('')
const visible = computed(() =>
  projects.value.filter((project) => {
    const text = query.value.trim().toLocaleLowerCase()
    return (
      (!text || `${project.name} ${project.projectKey}`.toLocaleLowerCase().includes(text)) &&
      (status.value === 'ALL' ||
        (status.value === 'OPEN'
          ? !['ARCHIVED', 'COMPLETED'].includes(project.status)
          : project.status === status.value))
    )
  }),
)
const parentName = (project: Project) => projects.value.find((entry) => entry.id === project.parentId)?.name
async function load() {
  busy.value = true
  error.value = ''
  try {
    projects.value = await listProjectTree()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
function clearFilters() {
  query.value = ''
  status.value = 'ALL'
}
onMounted(load)
</script>

<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">PROJECT SPACE</span>
        <h1>项目空间</h1>
        <p class="muted">先处理待办工作，或选择项目查看任务、资料和排期。左侧目录保留完整项目层级。</p>
      </div>
      <div class="heading-actions">
        <RouterLink to="/my-work?tab=work"
          ><ElButton type="primary"><AppIcon name="tasks" />处理我的工作</ElButton></RouterLink
        >
      </div>
    </div>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon />
      <ElButton @click="load">重新加载</ElButton>
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!projects.length" class="state-card empty-card">
      <ElEmpty
        :description="
          auth.user?.platformAdmin
            ? '还没有项目，请从项目目录的“＋ 顶层”创建第一个项目'
            : '你还未加入项目，请联系项目经理将你加入项目并分配角色'
        "
      />
      <p class="muted">加入项目后，就能查看资料、接收任务并参与协作。</p>
    </div>
    <template v-else>
      <div class="filter-toolbar section-panel project-search">
        <ElInput v-model="query" clearable placeholder="搜索项目名称或编号" aria-label="搜索项目" />
        <ElSelect v-model="status" aria-label="项目状态">
          <ElOption value="OPEN" label="未结束的项目" />
          <ElOption value="ALL" label="全部项目" />
          <ElOption value="COMPLETED" label="已完成" />
          <ElOption value="ARCHIVED" label="已归档" />
        </ElSelect>
        <span class="muted">{{ visible.length }} 个项目</span>
      </div>
      <ElEmpty v-if="!visible.length" description="没有符合条件的项目"
        ><ElButton @click="clearFilters">查看全部项目</ElButton></ElEmpty
      >
      <div v-else class="project-grid">
        <article v-for="project in visible" :key="project.id" class="project-card">
          <div class="project-card-top">
            <span class="project-key">{{ project.projectKey }}</span>
            <div class="card-state-actions">
              <ElTag :type="projectStatusType(project.status)" effect="light">{{
                projectStatusLabel(project.status)
              }}</ElTag>
              <ActionMenu v-if="project.canDelete" :label="`${project.name}的项目操作`">
                <template #extra>
                  <EntityDeleteButton
                    :project-id="project.id"
                    :kind="project.parentId ? '子项目' : '项目'"
                    @deleted="load"
                  >
                    <template #trigger="{ open, loading }">
                      <ElDropdownItem class="is-danger" :disabled="loading" @click="open"
                        ><AppIcon name="trash" />删除{{
                          project.parentId ? '子项目' : '项目'
                        }}</ElDropdownItem
                      >
                    </template>
                  </EntityDeleteButton>
                </template>
              </ActionMenu>
            </div>
          </div>
          <RouterLink :to="`/projects/${project.id}`"
            ><h2>{{ project.name }}</h2></RouterLink
          >
          <p v-if="parentName(project)" class="muted">上级项目：{{ parentName(project) }}</p>
          <p class="muted">创建者：{{ project.creatorName || '待核验' }}</p>
          <p>
            {{ priorityLabel(project.priority)
            }}<span v-if="project.targetDate"> · 目标 {{ project.targetDate }}</span>
          </p>
          <div class="project-quick-links">
            <RouterLink :to="`/projects/${project.id}/work-items`">工作项 →</RouterLink>
            <RouterLink :to="`/projects/${project.id}/documents`">资料</RouterLink>
            <RouterLink :to="`/projects/${project.id}/plan/timeline`">计划</RouterLink>
          </div>
        </article>
      </div>
    </template>
  </section>
</template>
