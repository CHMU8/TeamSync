<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessage,
  ElOption,
  ElSelect,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import {
  attachmentUrl,
  listMentionCandidates,
  publishDocument,
  removeDraftAttachment,
  saveDraft,
  uploadAttachment,
} from './api'
import type { DocumentType, Draft } from './api'
import type { AccountOption } from '../accounts/api'
import { renderMarkdown } from './markdown'

const props = defineProps<{
  draft: Draft
  type: DocumentType
  projectId: string
  documentId: string
  nextVersionNumber: number
  draftDirty: boolean
  archived: boolean
}>()
const emit = defineEmits<{ changed: []; published: [] }>()
const form = reactive({
  title: '',
  summary: '',
  body: '',
  linkUrl: '',
  linkKind: null as 'FIXED' | 'LIVE' | null,
  openApiSource: '',
})
const publishForm = reactive({
  versionLabel: '',
  changeSummary: '',
  notifyUserIds: [] as string[],
  confirmUserIds: [] as string[],
})
const candidates = ref<AccountOption[]>([])
const publishing = ref(false)
const busy = ref(false)
const error = ref('')
const fileInput = ref<HTMLInputElement | null>(null)
const apiFileInput = ref<HTMLInputElement | null>(null)
const previewHtml = computed(() => renderMarkdown(form.body))
const unsaved = computed(
  () =>
    form.title !== props.draft.title ||
    form.summary !== props.draft.summary ||
    form.body !== props.draft.body ||
    form.linkUrl !== (props.draft.linkUrl || '') ||
    form.linkKind !== props.draft.linkKind ||
    form.openApiSource !== (props.draft.openapiJson || ''),
)
watch(
  () => props.draft,
  (draft) => {
    Object.assign(form, {
      title: draft.title,
      summary: draft.summary,
      body: draft.body,
      linkUrl: draft.linkUrl || '',
      linkKind: draft.linkKind,
      openApiSource: draft.openapiJson || '',
    })
  },
  { immediate: true },
)
async function save() {
  if (busy.value || props.archived) return
  busy.value = true
  error.value = ''
  try {
    await saveDraft(props.projectId, props.documentId, { ...form, revision: props.draft.revision })
    ElMessage.success('草稿已保存，不会发送更新通知')
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
async function uploadFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || props.archived) return
  if (file.size > 20 * 1024 * 1024) {
    error.value = '单个附件不能超过 20 MiB'
    input.value = ''
    return
  }
  if (unsaved.value) {
    error.value = '请先保存当前草稿，再上传附件'
    input.value = ''
    return
  }
  busy.value = true
  error.value = ''
  try {
    await uploadAttachment(props.projectId, props.documentId, props.draft.revision, file)
    ElMessage.success('附件已加入草稿')
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
    input.value = ''
  }
}
async function removeFile(id: string) {
  if (unsaved.value) {
    error.value = '请先保存当前草稿，再调整附件'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await removeDraftAttachment(props.projectId, props.documentId, props.draft.revision, id)
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
async function importOpenApi(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  if (file.size > 1024 * 1024) {
    error.value = 'OpenAPI 文件不能超过 1 MiB'
    input.value = ''
    return
  }
  form.openApiSource = await file.text()
  input.value = ''
}
async function openPublish() {
  if (unsaved.value) {
    error.value = '请先保存草稿，再正式发布'
    return
  }
  if (!props.draftDirty) {
    error.value = '草稿没有待发布的变更'
    return
  }
  Object.assign(publishForm, {
    versionLabel: `v${props.nextVersionNumber}`,
    changeSummary: '',
    notifyUserIds: [],
    confirmUserIds: [],
  })
  error.value = ''
  try {
    candidates.value = await listMentionCandidates(props.projectId, props.documentId)
    publishing.value = true
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function publish() {
  if (busy.value) return
  if (!publishForm.versionLabel.trim() || !publishForm.changeSummary.trim()) {
    error.value = '请填写版本号和变更说明'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await publishDocument(props.projectId, props.documentId, {
      ...publishForm,
      revision: props.draft.revision,
    })
    publishing.value = false
    ElMessage.success('正式版本已发布，相关成员已收到通知')
    emit('published')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <article class="detail-panel section-panel">
    <div class="section-title">
      <div>
        <span class="eyebrow">WORKING DRAFT</span>
        <h2>编辑草稿</h2>
        <p class="muted">草稿保存不会通知成员；正式发布后才生成不可覆盖的版本。</p>
      </div>
      <div class="heading-actions">
        <ElButton :disabled="archived || busy || !unsaved" :loading="busy" @click="save">保存草稿</ElButton
        ><ElButton type="primary" :disabled="archived || busy || !draftDirty" @click="openPublish"
          >正式发布</ElButton
        >
      </div>
    </div>
    <ElAlert
      v-if="archived"
      title="归档项目只读，恢复项目后才能修改资料。"
      type="warning"
      :closable="false"
      show-icon
      class="form-alert"
    />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElForm label-position="top" @submit.prevent="save"
      ><ElFormItem label="资料标题"
        ><ElInput v-model="form.title" maxlength="200" :disabled="archived || busy"
      /></ElFormItem>
      <ElFormItem label="摘要"
        ><ElInput
          v-model="form.summary"
          type="textarea"
          :rows="2"
          maxlength="2000"
          :disabled="archived || busy"
      /></ElFormItem>
      <div class="editor-grid">
        <ElFormItem label="Markdown 正文"
          ><ElInput v-model="form.body" type="textarea" :rows="16" :disabled="archived || busy" />
          <p class="field-help">
            支持标题、列表、引用、代码块、加粗和安全链接。点击正式版段落可关联评论。
          </p></ElFormItem
        >
        <div>
          <label class="editor-label">预览</label>
          <div class="markdown-preview editor-preview" v-html="previewHtml"></div>
        </div>
      </div>
      <ElFormItem v-if="type === 'PROTOTYPE' || type === 'UI'" label="外部或内网设计链接"
        ><ElInput v-model="form.linkUrl" placeholder="https://..." :disabled="archived || busy"
      /></ElFormItem>
      <ElFormItem v-if="form.linkUrl" label="外链类型"
        ><ElSelect v-model="form.linkKind" :disabled="archived || busy"
          ><ElOption value="FIXED" label="固定版本链接" /><ElOption
            value="LIVE"
            label="实时链接，内容可能继续变化" /></ElSelect
      ></ElFormItem>
      <template v-if="type === 'API'"
        ><ElFormItem label="OpenAPI 3.x JSON / YAML 契约"
          ><ElInput
            v-model="form.openApiSource"
            type="textarea"
            :rows="12"
            placeholder="可粘贴契约，也可导入文件"
            :disabled="archived || busy" /></ElFormItem
        ><input
          ref="apiFileInput"
          class="visually-hidden"
          type="file"
          accept=".json,.yaml,.yml,application/json,text/yaml"
          @change="importOpenApi"
        /><ElButton :disabled="archived || busy" @click="apiFileInput?.click()">导入 OpenAPI 文件</ElButton>
        <p class="field-help">保存时校验 OpenAPI 版本、info、paths 与内部引用；不读取外部 $ref。</p></template
      >
    </ElForm>
    <section class="version-section">
      <div class="section-title">
        <h3>本次草稿附件</h3>
        <div>
          <input
            ref="fileInput"
            class="visually-hidden"
            type="file"
            accept="image/png,image/jpeg,image/webp,application/pdf"
            @change="uploadFile"
          /><ElButton :disabled="archived || busy" @click="fileInput?.click()">上传图片或 PDF</ElButton>
        </div>
      </div>
      <p class="field-help">
        每次正式发布固定当时的附件；新版本如需沿用，请重新上传。单个文件不超过 20 MiB。
      </p>
      <div class="attachment-list">
        <div v-for="attachment in draft.attachments" :key="attachment.id" class="attachment-link">
          <a :href="attachmentUrl(projectId, documentId, attachment.id)">{{ attachment.fileName }}</a
          ><ElButton text type="danger" :disabled="archived || busy" @click="removeFile(attachment.id)"
            >移除</ElButton
          >
        </div>
        <p v-if="!draft.attachments.length" class="muted">暂无附件</p>
      </div>
    </section>
    <ElDialog
      v-model="publishing"
      title="正式发布资料"
      width="min(600px, 94vw)"
      :close-on-click-modal="!busy"
      :show-close="!busy"
      ><ElAlert
        v-if="error"
        :title="error"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      /><ElForm label-position="top" @submit.prevent="publish"
        ><ElFormItem label="版本号"
          ><ElInput v-model="publishForm.versionLabel" maxlength="64" :disabled="busy" /></ElFormItem
        ><ElFormItem label="本次变更说明"
          ><ElInput
            v-model="publishForm.changeSummary"
            type="textarea"
            :rows="3"
            maxlength="2000"
            :disabled="busy" /></ElFormItem
        ><ElFormItem label="额外通知成员"
          ><ElSelect
            v-model="publishForm.notifyUserIds"
            multiple
            filterable
            clearable
            placeholder="可选；研发和测试成员默认收到更新通知"
            :disabled="busy"
            ><ElOption
              v-for="member in candidates"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect></ElFormItem
        ><ElFormItem label="需要确认此版本的成员"
          ><ElSelect
            v-model="publishForm.confirmUserIds"
            multiple
            filterable
            clearable
            placeholder="可选；所选成员将获得版本确认待办"
            :disabled="busy"
            ><ElOption
              v-for="member in candidates"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect></ElFormItem></ElForm
      ><template #footer
        ><ElButton :disabled="busy" @click="publishing = false">取消</ElButton
        ><ElButton type="primary" :loading="busy" @click="publish">发布版本</ElButton></template
      ></ElDialog
    >
  </article>
</template>
