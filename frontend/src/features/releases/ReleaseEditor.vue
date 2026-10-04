<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElButton, ElForm, ElFormItem, ElInput, ElMessageBox, ElOption, ElSelect } from 'element-plus'
import type { ProjectMember } from '../projects/api'
import type { ReleaseInput } from './api'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
const props = defineProps<{
  initial: ReleaseInput
  members: ProjectMember[]
  busy: boolean
  editing?: boolean
}>()
const emit = defineEmits<{ submit: [input: ReleaseInput]; cancel: [] }>()
const form = reactive({ ...props.initial })
const saved = ref(JSON.stringify(form))
const dirty = computed(() => JSON.stringify(form) !== saved.value)
function markSaved() {
  saved.value = JSON.stringify(form)
}
async function confirmDiscard() {
  if (props.busy) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('交付版本信息尚未保存，离开会丢弃这些输入。', '信息尚未保存', {
      confirmButtonText: '放弃并继续',
      cancelButtonText: '继续填写',
      type: 'warning',
    })
    markSaved()
    return true
  } catch {
    return false
  }
}
const unregister = registerContextLeaveCheck(confirmDiscard)
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
onMounted(() => globalThis.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => {
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
defineExpose({ confirmDiscard, markSaved })
function submit() {
  if (!props.busy) emit('submit', { ...form })
}
</script>
<template>
  <ElForm label-position="top" @submit.prevent="submit">
    <div class="work-form-grid">
      <ElFormItem label="交付版本号" required
        ><ElInput
          v-model="form.versionLabel"
          maxlength="64"
          placeholder="例如 v1.0.0"
          :disabled="busy || editing"
        />
        <p class="field-help">用于关联工作项，创建后保持固定。</p></ElFormItem
      >
      <ElFormItem label="交付标题"
        ><ElInput v-model="form.title" maxlength="200" placeholder="例如 学生端首版交付" :disabled="busy"
      /></ElFormItem>
      <ElFormItem label="交付负责人" required
        ><ElSelect v-model="form.ownerId" filterable :disabled="busy"
          ><ElOption
            v-for="member in members.filter((m) => m.enabled)"
            :key="member.id"
            :value="member.id"
            :label="member.displayName" /></ElSelect
      ></ElFormItem>
      <ElFormItem label="目标日期"
        ><input v-model="form.targetDate" type="date" class="plain-input" :disabled="busy"
      /></ElFormItem>
      <ElFormItem label="准备状态"
        ><ElSelect v-model="form.status" :disabled="busy"
          ><ElOption value="PLANNED" label="计划中" /><ElOption value="READY" label="待发布" /></ElSelect
      ></ElFormItem>
    </div>
    <ElFormItem label="版本说明"
      ><ElInput v-model="form.description" type="textarea" :rows="3" maxlength="20000" :disabled="busy"
    /></ElFormItem>
    <ElFormItem label="发布说明草稿"
      ><ElInput
        v-model="form.releaseNotes"
        type="textarea"
        :rows="4"
        maxlength="20000"
        placeholder="交付内容、影响范围与使用说明；支持 Markdown"
        :disabled="busy"
    /></ElFormItem>
    <p class="field-help">版本信息与发布说明对项目成员可见；关联工作项和资料仍遵守原有范围权限。</p>
    <div class="dialog-form-actions">
      <ElButton :disabled="busy" @click="emit('cancel')">取消</ElButton
      ><ElButton type="primary" native-type="submit" :loading="busy">{{
        editing ? '保存' : '创建版本'
      }}</ElButton>
    </div>
  </ElForm>
</template>
