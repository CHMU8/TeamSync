<script setup lang="ts">
import { ref, watch } from 'vue'
import { ElAlert, ElButton, ElDialog, ElFormItem, ElInput, ElMessage, ElSkeleton } from 'element-plus'
import { ApiError, errorMessage } from '../../shared/http'
import { deleteEntity, previewEntityDeletion } from './api'
import type { DeletionPreview } from './api'

const props = defineProps<{ projectId: string; subsystemId?: string; kind?: string; text?: boolean }>()
const emit = defineEmits<{ deleted: [] }>()
const dialog = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const name = ref('')
const preview = ref<DeletionPreview | null>(null)
let request = 0

watch(
  () => [props.projectId, props.subsystemId],
  () => {
    request++
    dialog.value = false
    preview.value = null
    loading.value = false
  },
)
async function open() {
  if (saving.value || loading.value) return
  const current = ++request
  dialog.value = true
  loading.value = true
  error.value = ''
  name.value = ''
  preview.value = null
  try {
    const result = await previewEntityDeletion(props.projectId, props.subsystemId)
    if (current === request) preview.value = result
  } catch (cause) {
    if (current === request) error.value = errorMessage(cause)
  } finally {
    if (current === request) loading.value = false
  }
}
async function confirm() {
  if (saving.value || !preview.value || name.value !== preview.value.name) return
  saving.value = true
  error.value = ''
  const current = request
  const kind = props.kind || '对象'
  try {
    await deleteEntity(props.projectId, props.subsystemId, {
      confirmName: name.value,
      confirmationToken: preview.value.confirmationToken,
    })
    dialog.value = false
    globalThis.dispatchEvent(new Event('teamsync:projects-changed'))
    ElMessage.success(`${kind}及其关联内容已删除`)
    if (current === request) emit('deleted')
  } catch (cause) {
    error.value = errorMessage(cause)
    if (cause instanceof ApiError && cause.code === 'DELETE_SCOPE_CHANGED') {
      preview.value = null
      name.value = ''
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <slot name="trigger" :open="open" :loading="loading">
    <ElButton type="danger" :text="text" :plain="!text" :loading="loading" @click="open">
      删除{{ kind || '对象' }}
    </ElButton>
  </slot>
  <ElDialog
    v-model="dialog"
    :title="`确认删除${kind || '对象'}`"
    width="min(540px, 92vw)"
    :show-close="!saving"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    append-to-body
  >
    <ElSkeleton v-if="loading" :rows="3" animated />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <template v-if="preview && !loading">
      <ElAlert
        :title="`“${preview.name}”及以下关联内容将永久删除，无法撤销。`"
        type="warning"
        :closable="false"
        show-icon
      />
      <ul class="deletion-impact">
        <li v-if="preview.kind === 'PROJECT'">{{ preview.childProjectCount }} 个下级项目</li>
        <li v-if="preview.kind === 'PROJECT'">{{ preview.subsystemCount }} 个子系统</li>
        <li>{{ preview.workItemCount }} 个工作项（需求、任务、BUG）</li>
        <li>{{ preview.documentCount }} 份资料及其版本、评论</li>
        <li>{{ preview.attachmentCount }} 个附件</li>
        <li v-if="preview.ganttPlanCount">{{ preview.ganttPlanCount }} 份甘特计划</li>
        <li v-if="preview.releaseCount">{{ preview.releaseCount }} 个交付版本及发布记录</li>
        <li v-if="preview.ganttTaskCount">{{ preview.ganttTaskCount }} 个甘特计划任务</li>
      </ul>
      <ElFormItem :label="`请输入“${preview.name}”完成二次确认`">
        <ElInput v-model="name" :disabled="saving" autocomplete="off" aria-label="确认删除名称" />
      </ElFormItem>
    </template>
    <template #footer>
      <ElButton :disabled="saving" @click="dialog = false">取消</ElButton>
      <ElButton v-if="error" :disabled="saving || loading" @click="open">重新查看删除范围</ElButton>
      <ElButton
        type="danger"
        :loading="saving"
        :disabled="loading || !preview || name !== preview.name"
        @click="confirm"
        >确认删除全部关联内容</ElButton
      >
    </template>
  </ElDialog>
</template>
