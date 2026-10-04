<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElAlert, ElButton, ElMessage, ElMessageBox } from 'element-plus'
import StatusBadge from '../../shared/StatusBadge.vue'
import { errorMessage } from '../../shared/http'
import { getProjectSummary, projectStatusLabel, restoreProject, updateProject } from './api'
import type { Project } from './api'
const props = defineProps<{ project: Project; canChange: boolean; canSwitchRole?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const saving = ref(false),
  error = ref('')
const steps = ['PLANNING', 'ACTIVE', 'COMPLETED']
const explanation = computed(
  () =>
    (
      ({
        PLANNING: '准备成员、需求和计划；准备就绪后开始项目。',
        ACTIVE: '团队正在推进实施与交付，交付确认后可标记完成。',
        PAUSED: '项目暂时暂停，确认可以继续后恢复推进。',
        COMPLETED: '项目交付已确认完成；需要补充工作时可重新开启。',
        ARCHIVED: '项目已归档，内容只读；恢复后可以继续推进。',
      }) as Record<string, string>
    )[props.project.status] || '由项目经理确认当前阶段。',
)
const actions = computed(
  () =>
    (
      ({
        PLANNING: [{ status: 'ACTIVE', label: '开始项目' }],
        ACTIVE: [
          { status: 'COMPLETED', label: '标记完成' },
          { status: 'PAUSED', label: '暂停项目' },
        ],
        PAUSED: [{ status: 'ACTIVE', label: '恢复推进' }],
        COMPLETED: [{ status: 'ACTIVE', label: '重新开启' }],
        ARCHIVED: [{ status: 'RESTORE', label: '恢复项目' }],
      }) as Record<string, { status: string; label: string }[]>
    )[props.project.status] || [],
)
async function advance(status: string) {
  if (saving.value || !props.canChange) return
  saving.value = true
  error.value = ''
  try {
    if (status === 'COMPLETED') {
      const summary = await getProjectSummary(props.project.id)
      const remaining = summary.effectiveLeafTasks - summary.completedLeafTasks
      const pending = remaining || summary.openBugs || summary.blockedItems
      try {
        await ElMessageBox.confirm(
          pending
            ? `当前可见范围仍有 ${remaining} 个未完成叶子任务、${summary.openBugs} 个未关闭 BUG、${summary.blockedItems} 项阻塞。确认项目已交付完成？工作项会保留各自状态。`
            : '确认本项目已完成交付？之后仍可重新开启项目。',
          '确认项目完成',
          { confirmButtonText: '确认完成', cancelButtonText: '继续推进', type: pending ? 'warning' : 'info' },
        )
      } catch {
        return
      }
    }
    if (status === 'RESTORE') await restoreProject(props.project.id, props.project.revision)
    else await updateProject(props.project.id, { ...props.project, status })
    ElMessage.success(status === 'RESTORE' ? '项目已恢复' : `项目已调整为${projectStatusLabel(status)}`)
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <article class="project-lifecycle section-panel" aria-label="项目阶段">
    <div class="project-lifecycle-main">
      <div>
        <div class="project-lifecycle-title">
          <h2>项目阶段</h2>
          <StatusBadge kind="project-status" :value="project.status" />
        </div>
        <p>{{ explanation }}</p>
      </div>
      <div v-if="canChange" class="project-lifecycle-actions">
        <ElButton
          v-for="(action, index) in actions"
          :key="action.status"
          :type="index === 0 ? 'primary' : undefined"
          :disabled="saving"
          :loading="saving && index === 0"
          @click="advance(action.status)"
          >{{ action.label }}</ElButton
        >
      </div>
      <span v-else class="field-help lifecycle-role-help"
        >由项目经理推进阶段<span v-if="canSwitchRole">可在右上角切换至研发经理角色</span></span
      >
    </div>
    <div class="project-lifecycle-steps">
      <template v-for="(step, index) in steps" :key="step"
        ><span v-if="index" aria-hidden="true">→</span
        ><StatusBadge v-if="project.status === step" kind="project-status" :value="step" /><span v-else>{{
          projectStatusLabel(step)
        }}</span></template
      ><span class="project-lifecycle-help">新建项目从筹备中开始，工作项流转不会自动改变项目阶段。</span>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon />
  </article>
</template>
