<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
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
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import {
  attachmentPreviewUrl,
  attachmentUrl,
  getDocument,
  listMentionCandidates,
  publishDocument,
  removeDraftAttachment,
  reuseDocumentAttachments,
  saveDraft,
  uploadAttachment,
} from './api'
import type { Attachment, DocumentType, Draft, DraftFields } from './api'
import type { AccountOption } from '../accounts/api'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))

const props = defineProps<{
  draft: Draft
  type: DocumentType
  projectId: string
  documentId: string
  nextVersionNumber: number
  draftDirty: boolean
  archived: boolean
  reusableVersionId?: string | null
  reusableAttachmentCount?: number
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
useVisibleErrors(error)
const fileInput = ref<HTMLInputElement | null>(null)
const apiFileInput = ref<HTMLInputElement | null>(null)
const localRevision = ref(props.draft.revision)
const localAttachments = ref<Attachment[]>([...props.draft.attachments])
const savedFields = ref<DraftFields>({
  title: props.draft.title,
  summary: props.draft.summary,
  body: props.draft.body,
  linkUrl: props.draft.linkUrl || '',
  linkKind: props.draft.linkKind,
  openApiSource: props.draft.openapiJson || '',
})
const uploadingImages = ref(0)
const leaveDialog = ref(false)
let resolveLeave: ((value: boolean) => void) | undefined
let leaveDecision: Promise<boolean> | undefined
let initialized = false
const unsaved = computed(
  () =>
    form.title !== savedFields.value.title ||
    form.summary !== savedFields.value.summary ||
    form.body !== savedFields.value.body ||
    form.linkUrl !== savedFields.value.linkUrl ||
    form.linkKind !== savedFields.value.linkKind ||
    form.openApiSource !== savedFields.value.openApiSource,
)
watch(
  () => props.draft,
  (draft) => {
    // A delayed refresh must not replace edits made after the last save.
    if (initialized && unsaved.value) return
    const fields = {
      title: draft.title,
      summary: draft.summary,
      body: draft.body,
      linkUrl: draft.linkUrl || '',
      linkKind: draft.linkKind,
      openApiSource: draft.openapiJson || '',
    }
    Object.assign(form, fields)
    savedFields.value = fields
    localRevision.value = draft.revision
    localAttachments.value = [...draft.attachments]
    initialized = true
  },
  { immediate: true },
)
async function save() {
  if (busy.value || uploadingImages.value || props.archived) return false
  if (form.summary.length > 2000 || form.body.length > 200_000) {
    error.value = '摘要不能超过 2000 字符，正文不能超过 20 万字符'
    return false
  }
  busy.value = true
  error.value = ''
  try {
    const result = await saveDraft(props.projectId, props.documentId, {
      ...form,
      revision: localRevision.value,
    })
    localRevision.value = result.draft!.revision
    savedFields.value = { ...form }
    ElMessage.success('草稿已保存，不会发送更新通知')
    emit('changed')
    return true
  } catch (cause) {
    error.value = errorMessage(cause)
    return false
  } finally {
    busy.value = false
  }
}
function finishLeave(value: boolean) {
  leaveDialog.value = false
  resolveLeave?.(value)
  resolveLeave = undefined
  leaveDecision = undefined
}
async function saveAndLeave() {
  if (await save()) finishLeave(true)
}
function discardAndLeave() {
  Object.assign(form, savedFields.value)
  finishLeave(true)
}
function confirmLeave(): Promise<boolean> {
  if (busy.value || uploadingImages.value) {
    error.value = '正在保存或上传，请完成后再离开'
    return Promise.resolve(false)
  }
  if (!unsaved.value) return Promise.resolve(true)
  if (leaveDecision) return leaveDecision
  leaveDialog.value = true
  leaveDecision = new Promise<boolean>((resolve) => {
    resolveLeave = resolve
  })
  return leaveDecision
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (!unsaved.value && !busy.value && !uploadingImages.value) return
  event.preventDefault()
  event.returnValue = ''
}
let removeContextCheck: (() => void) | undefined
onMounted(() => {
  globalThis.addEventListener('beforeunload', beforeUnload)
  removeContextCheck = registerContextLeaveCheck(confirmLeave)
})
onBeforeUnmount(() => {
  removeContextCheck?.()
  globalThis.removeEventListener('beforeunload', beforeUnload)
  finishLeave(false)
})
defineExpose({ confirmLeave, unsaved })
async function reuseAttachments() {
  if (!props.reusableVersionId || busy.value || uploadingImages.value || props.archived) return
  if (unsaved.value) {
    error.value = '请先保存草稿，再沿用上一版附件'
    return
  }
  const projectId = props.projectId,
    documentId = props.documentId
  busy.value = true
  error.value = ''
  try {
    const result = await reuseDocumentAttachments(
      projectId,
      documentId,
      props.reusableVersionId,
      localRevision.value,
    )
    if (props.projectId !== projectId || props.documentId !== documentId) return
    localRevision.value = result.draft!.revision
    localAttachments.value = [...result.draft!.attachments]
    emit('changed')
    ElMessage.success('上一版附件已沿用到草稿，已发布版本保持原样')
  } catch (cause) {
    if (props.projectId === projectId && props.documentId === documentId) error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
async function uploadFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || props.archived || uploadingImages.value) return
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
    await uploadAttachment(props.projectId, props.documentId, localRevision.value, file)
    const current = await getDocument(props.projectId, props.documentId)
    localRevision.value = current.draft!.revision
    localAttachments.value = [...current.draft!.attachments]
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
    await removeDraftAttachment(props.projectId, props.documentId, localRevision.value, id)
    const current = await getDocument(props.projectId, props.documentId)
    localRevision.value = current.draft!.revision
    localAttachments.value = [...current.draft!.attachments]
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
let inlineUploadQueue: Promise<unknown> = Promise.resolve()
function uploadInlineImage(file: File): Promise<string> {
  uploadingImages.value += 1
  const operation = inlineUploadQueue.then(async () => {
    if (props.archived) throw new Error('归档项目不能上传图片')
    if (unsaved.value) {
      const saved = await saveDraft(props.projectId, props.documentId, {
        ...form,
        revision: localRevision.value,
      })
      localRevision.value = saved.draft!.revision
      savedFields.value = { ...form }
    }
    const attachment = await uploadAttachment(props.projectId, props.documentId, localRevision.value, file)
    const current = await getDocument(props.projectId, props.documentId)
    localRevision.value = current.draft!.revision
    localAttachments.value = [...current.draft!.attachments]
    return attachmentPreviewUrl(props.projectId, props.documentId, attachment.id)
  })
  inlineUploadQueue = operation.catch(() => undefined)
  return operation.finally(() => {
    uploadingImages.value -= 1
  })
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
  if (uploadingImages.value) return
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
  if (busy.value || uploadingImages.value) return
  if (!publishForm.versionLabel.trim() || !publishForm.changeSummary.trim()) {
    error.value = '请填写版本号和变更说明'
    return
  }
  if (publishForm.changeSummary.length > 2000) {
    error.value = '变更说明不能超过 2000 字符'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await publishDocument(props.projectId, props.documentId, {
      ...publishForm,
      revision: localRevision.value,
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
        <ElButton :disabled="archived || busy || !!uploadingImages || !unsaved" :loading="busy" @click="save"
          >保存草稿</ElButton
        ><ElButton
          type="primary"
          :disabled="archived || busy || !!uploadingImages || !draftDirty"
          @click="openPublish"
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
        ><RichTextEditor
          v-model="form.summary"
          label="资料摘要"
          compact
          :max-length="2000"
          :disabled="archived || busy"
          :image-upload="uploadInlineImage"
      /></ElFormItem>
      <div class="editor-grid">
        <ElFormItem label="资料正文"
          ><RichTextEditor
            v-model="form.body"
            label="资料正文"
            :max-length="200000"
            :disabled="archived || busy"
            :image-upload="uploadInlineImage"
          />
          <p class="field-help">所见即所得；保存草稿后可正式发布。点击正式版段落可关联评论。</p></ElFormItem
        >
        <div class="editor-guide">
          <span class="eyebrow">写作提示</span>
          <strong>让每次交付都有清晰依据</strong>
          <p>可粘贴 Markdown、图片，或用工具栏插入标题、列表、表格和 LaTeX 公式。</p>
          <p>图片会先保存到本次草稿附件；写完后记得保存正文。</p>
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
          /><ElButton :disabled="archived || busy || !!uploadingImages" @click="fileInput?.click()"
            >上传图片或 PDF</ElButton
          >
          <ElButton
            v-if="reusableVersionId && reusableAttachmentCount"
            :disabled="archived || busy || !!uploadingImages"
            @click="reuseAttachments"
            >沿用上一版附件（{{ reusableAttachmentCount }}）</ElButton
          >
        </div>
      </div>
      <p class="field-help">正式发布固定当时的附件；新版本可沿用上一版或继续上传。单个文件不超过 20 MiB。</p>
      <div class="attachment-list">
        <div v-for="attachment in localAttachments" :key="attachment.id" class="attachment-link">
          <a :href="attachmentUrl(projectId, documentId, attachment.id)">{{ attachment.fileName }}</a
          ><ElButton
            text
            type="danger"
            :disabled="archived || busy || !!uploadingImages"
            @click="removeFile(attachment.id)"
            >移除</ElButton
          >
        </div>
        <p v-if="!localAttachments.length" class="muted">暂无附件</p>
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
          ><RichTextEditor
            v-model="publishForm.changeSummary"
            label="本次变更说明"
            compact
            :max-length="2000"
            :disabled="busy"
            :image-upload="uploadInlineImage" /></ElFormItem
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
        ><ElButton :disabled="busy || !!uploadingImages" @click="publishing = false">取消</ElButton
        ><ElButton type="primary" :loading="busy" :disabled="!!uploadingImages" @click="publish"
          >发布版本</ElButton
        ></template
      ></ElDialog
    >
    <ElDialog
      v-model="leaveDialog"
      title="草稿尚未保存"
      width="min(480px, 94vw)"
      :close-on-click-modal="false"
      :show-close="false"
      :close-on-press-escape="false"
    >
      <p>本次输入尚未保存。保存后继续，或回到草稿继续编辑。</p>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon />
      <template #footer>
        <ElButton :disabled="busy" @click="discardAndLeave">放弃修改</ElButton>
        <ElButton :disabled="busy" @click="finishLeave(false)">继续编辑</ElButton>
        <ElButton type="primary" :loading="busy" @click="saveAndLeave">保存并继续</ElButton>
      </template>
    </ElDialog>
  </article>
</template>
