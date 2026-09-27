<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { defineAsyncComponent, reactive, ref, watch } from 'vue'
import { ElAlert, ElButton, ElEmpty, ElOption, ElPagination, ElSelect, ElSkeleton, ElTag } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { renderMarkdown } from '../../shared/markdown'
import type { AccountOption } from '../accounts/api'
import { createComment, listComments, listMentionCandidates, resolveComment } from './api'
import type { Comment } from './api'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))

const props = defineProps<{
  projectId: string
  documentId: string
  versionId: string
  userId: string
  manager: boolean
  archived: boolean
  selectedLine: number | null
}>()
const comments = ref<Comment[]>([])
const candidates = ref<AccountOption[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
useVisibleErrors(error)
const replyTo = ref<Comment | null>(null)
const form = reactive({
  body: '',
  mentionUserIds: [] as string[],
  anchorLine: null as number | null,
  requestKey: globalThis.crypto.randomUUID(),
})
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [result, allowed] = await Promise.all([
      listComments(props.projectId, props.documentId, props.versionId, page.value),
      listMentionCandidates(props.projectId, props.documentId),
    ])
    if (current === requestId) {
      comments.value = result.items
      total.value = result.total
      candidates.value = allowed
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function reply(comment: Comment) {
  replyTo.value = comment.parentId
    ? comments.value.find((item) => item.id === comment.parentId) || comment
    : comment
  form.anchorLine = null
  form.requestKey = globalThis.crypto.randomUUID()
}
function cancelReply() {
  replyTo.value = null
  form.requestKey = globalThis.crypto.randomUUID()
}
watch(
  () => props.selectedLine,
  (line) => {
    if (line && !replyTo.value) form.anchorLine = line
  },
  { immediate: true },
)
watch(
  () => props.versionId,
  () => {
    page.value = 1
    replyTo.value = null
    form.anchorLine = props.selectedLine
    load()
  },
  { immediate: true },
)
watch(
  () => [form.body, form.mentionUserIds.join(','), form.anchorLine],
  () => {
    form.requestKey = globalThis.crypto.randomUUID()
  },
)
async function submit() {
  if (saving.value || props.archived) return
  if (!form.body.trim()) {
    error.value = '请填写评论内容'
    return
  }
  if (form.body.length > 10000) {
    error.value = '评论不能超过 10000 字符'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await createComment(props.projectId, props.documentId, {
      versionId: props.versionId,
      parentId: replyTo.value?.id || null,
      anchorLine: replyTo.value ? null : form.anchorLine,
      body: form.body,
      requestKey: form.requestKey,
      mentionUserIds: form.mentionUserIds,
    })
    Object.assign(form, {
      body: '',
      mentionUserIds: [],
      anchorLine: null,
      requestKey: globalThis.crypto.randomUUID(),
    })
    replyTo.value = null
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function setResolved(comment: Comment) {
  saving.value = true
  error.value = ''
  try {
    await resolveComment(props.projectId, props.documentId, comment.id, !comment.resolved)
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <article class="detail-panel section-panel">
    <div class="section-title">
      <div>
        <h2>版本讨论</h2>
        <p class="muted">评论与当前查看的固定版本绑定；@ 成员会生成通知和独立待办。</p>
      </div>
      <ElTag effect="plain">共 {{ total }} 条</ElTag>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElSkeleton v-if="busy" :rows="4" animated />
    <ElEmpty v-else-if="!comments.length" description="这个版本还没有讨论" />
    <div v-else class="comment-list">
      <div
        v-for="comment in comments"
        :id="`comment-${comment.id}`"
        :key="comment.id"
        class="comment-item"
        :class="{ 'comment-reply': comment.parentId }"
      >
        <div class="comment-meta">
          <strong>{{ comment.authorName }}</strong
          ><span>{{ new Date(comment.createdAt).toLocaleString('zh-CN') }}</span
          ><ElTag v-if="comment.anchorLine" size="small" effect="plain">第 {{ comment.anchorLine }} 行</ElTag
          ><ElTag v-if="comment.resolved" size="small" type="success" effect="plain">已解决</ElTag>
        </div>
        <div class="markdown-preview rich-content" v-html="renderMarkdown(comment.body)"></div>
        <div v-if="!archived" class="row-actions">
          <ElButton text type="primary" @click="reply(comment)">回复</ElButton
          ><ElButton
            v-if="!comment.parentId && (comment.authorId === userId || manager)"
            text
            @click="setResolved(comment)"
            >{{ comment.resolved ? '重新打开' : '标记已解决' }}</ElButton
          >
        </div>
      </div>
    </div>
    <ElPagination
      v-if="total > 50"
      v-model:current-page="page"
      :page-size="50"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="load"
    />
    <div v-if="!archived" class="comment-compose">
      <h3>{{ replyTo ? `回复 ${replyTo.authorName}` : '添加评论' }}</h3>
      <div v-if="replyTo || form.anchorLine" class="inbox-actions">
        <ElTag effect="plain">{{ replyTo ? '回复讨论' : `关联第 ${form.anchorLine} 行` }}</ElTag
        ><ElButton text @click="replyTo ? cancelReply() : (form.anchorLine = null)">取消关联</ElButton>
      </div>
      <RichTextEditor
        v-model="form.body"
        label="评论内容"
        compact
        :max-length="10000"
        placeholder="写下问题、影响或确认结果"
        :disabled="saving"
      />
      <div class="comment-compose-actions">
        <ElSelect
          v-model="form.mentionUserIds"
          multiple
          filterable
          clearable
          placeholder="@ 可访问此资料的成员"
          :disabled="saving"
          ><ElOption
            v-for="member in candidates.filter((item) => item.id !== userId)"
            :key="member.id"
            :value="member.id"
            :label="`${member.displayName} (${member.username})`" /></ElSelect
        ><ElButton type="primary" :loading="saving" @click="submit">发表评论</ElButton>
      </div>
    </div>
  </article>
</template>
