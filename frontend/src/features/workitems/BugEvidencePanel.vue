<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { ElAlert, ElButton, ElDialog, ElFormItem, ElInput, ElMessageBox } from 'element-plus'
import type { WorkItem } from './api'
import { supplementBugEvidence } from './api'
import { errorMessage } from '../../shared/http'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
const props = defineProps<{ item: WorkItem }>()
const emit = defineEmits<{ saved: [] }>()
const open = ref(false),
  saving = ref(false),
  error = ref(''),
  baseline = ref('')
const form = reactive({ fixSummary: '', fixVersion: '', verificationNote: '', evidenceSource: '' })
const evidenceRevision = ref(0)
const snapshot = () => JSON.stringify(form)
const verify = computed(() => ['READY_TO_DEPLOY', 'CLOSED'].includes(props.item.status))
function show() {
  evidenceRevision.value = props.item.revision
  Object.assign(form, {
    fixSummary: props.item.fixSummary || '',
    fixVersion: props.item.fixVersion || '',
    verificationNote: props.item.verificationNote || '',
    evidenceSource: '',
  })
  baseline.value = snapshot()
  error.value = ''
  open.value = true
}
async function leave() {
  if (saving.value) return false
  if (!open.value || snapshot() === baseline.value) return true
  try {
    await ElMessageBox.confirm('历史证据尚未保存，是否放弃本次输入？', '补录尚未保存', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
    })
    return true
  } catch {
    return false
  }
}
async function close(done: () => void) {
  if (await leave()) done()
}
async function save() {
  if (saving.value) return
  if (
    !form.fixSummary.trim() ||
    !form.fixVersion.trim() ||
    (verify.value && !form.verificationNote.trim()) ||
    !form.evidenceSource.trim()
  ) {
    error.value = '请补齐修复说明、版本、所需回归记录和补录依据'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await supplementBugEvidence(props.item.projectId, props.item.id, {
      ...form,
      revision: evidenceRevision.value,
    })
    open.value = false
    emit('saved')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
const unregister = registerContextLeaveCheck(leave)
function unload(event: BeforeUnloadEvent) {
  if (open.value && (saving.value || snapshot() !== baseline.value)) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', unload)
onBeforeUnmount(() => {
  unregister()
  globalThis.removeEventListener('beforeunload', unload)
})
</script>
<template>
  <ElAlert
    title="这条历史 BUG 缺少所需的修复或回归证据，可补录已有真实记录。"
    type="warning"
    :closable="false"
    ><ElButton @click="show">补录历史证据</ElButton></ElAlert
  >
  <ElDialog
    v-model="open"
    title="补录历史 BUG 证据"
    width="min(650px,94vw)"
    :before-close="close"
    :close-on-click-modal="false"
    :show-close="!saving"
  >
    <p>补录只补齐缺失证据，不改变 BUG 状态，不覆盖已有证据；已发布交付清单仍保留发布时记录。</p>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" />
    <ElFormItem label="修复说明" required
      ><ElInput
        v-model="form.fixSummary"
        aria-label="补录修复说明"
        type="textarea"
        :rows="3"
        maxlength="10000"
        :disabled="saving || !!item.fixSummary?.trim()"
    /></ElFormItem>
    <ElFormItem label="修复版本" required
      ><ElInput
        v-model="form.fixVersion"
        aria-label="补录修复版本"
        maxlength="64"
        :disabled="saving || !!item.fixVersion?.trim()"
    /></ElFormItem>
    <ElFormItem v-if="verify" label="测试回归记录" required
      ><ElInput
        v-model="form.verificationNote"
        aria-label="补录回归记录"
        type="textarea"
        :rows="3"
        maxlength="10000"
        :disabled="saving || !!item.verificationNote?.trim()"
    /></ElFormItem>
    <ElFormItem label="补录依据" required
      ><ElInput
        v-model="form.evidenceSource"
        aria-label="补录依据"
        type="textarea"
        :rows="2"
        maxlength="2000"
        :disabled="saving"
        placeholder="例如历史测试报告、发布记录或可核验链接"
    /></ElFormItem>
    <template #footer
      ><ElButton :disabled="saving" @click="close(() => (open = false))">取消</ElButton
      ><ElButton type="primary" :loading="saving" @click="save">保存补录</ElButton></template
    >
  </ElDialog>
</template>
