<script setup lang="ts">
import { ElButton, ElTag } from 'element-plus'
import type { CodeScope, CodeReference } from './api'
defineProps<{ items: (CodeScope | CodeReference)[]; removable?: boolean; disabled?: boolean }>()
defineEmits<{ unlink: [reference: CodeReference] }>()
const stateLabel = (state: string) =>
  ({ PUSHED: '已推送', OPENED: '进行中', MERGED: '已合并', CLOSED: '已关闭', LOCKED: '已锁定' })[state] ||
  state
</script>
<template>
  <div v-if="items.length" class="code-reference-cards">
    <article
      v-for="item in items"
      :key="'referenceId' in item ? item.referenceId : item.id"
      class="code-reference-card"
    >
      <div class="code-title">
        <template v-if="item.kind === 'MANUAL'">
          <ElTag size="small" type="warning">手动填写 · 未核验</ElTag>
          <a v-if="item.url" :href="item.url" target="_blank" rel="noopener noreferrer"
            >{{ item.manualInput }} ↗</a
          >
          <span v-else class="manual-code-value">{{ item.manualInput }}</span>
        </template>
        <template v-else>
          <ElTag size="small" :type="item.kind === 'MR' ? 'success' : 'info'">{{
            item.kind === 'MR' ? `MR !${item.externalId}` : item.sha.slice(0, 10)
          }}</ElTag
          ><a :href="item.url" target="_blank" rel="noopener noreferrer"
            >{{ item.title || '查看代码变更' }} ↗</a
          ><span class="code-state">{{ stateLabel(item.state) }}</span>
        </template>
      </div>
      <p v-if="item.kind !== 'MANUAL'" class="code-meta">
        {{ item.repositoryName }} · {{ item.branchName }} · Git 作者 {{ item.authorName || '未提供' }}
      </p>
      <p v-if="'referenceId' in item" class="code-meta">
        {{ item.linkSource === 'GITLAB' ? 'GitLab 自动关联' : `关联人：${item.linkedByName || '成员'}`
        }}<RouterLink v-if="item.commentId" :to="item.sourceUrl">定位评论</RouterLink
        ><ElButton v-if="removable" text size="small" :disabled="disabled" @click="$emit('unlink', item)"
          >解除关联</ElButton
        >
      </p>
      <details v-if="item.kind !== 'MANUAL' && item.matchedPaths.length">
        <summary>{{ item.mapping.name }} · 首次匹配 {{ item.matchedPaths.length }} 个路径</summary>
        <ul>
          <li v-for="path in item.matchedPaths" :key="path">
            <code>{{ path }}</code>
          </li>
        </ul>
      </details>
      <div v-if="item.kind !== 'MANUAL' && item.workItems?.length" class="linked-work">
        <RouterLink
          v-for="work in item.workItems"
          :key="`${work.id}:${work.commentId || ''}`"
          :to="work.sourceUrl"
          >#{{ work.workNumber }} {{ work.title }}{{ work.commentId ? ' · 评论' : '' }}</RouterLink
        >
      </div>
    </article>
  </div>
</template>
<style scoped>
.code-reference-cards {
  display: grid;
  gap: 10px;
  margin: 10px 0;
}
.code-reference-card {
  border: 1px solid #e1e7ef;
  border-radius: 9px;
  padding: 14px 16px;
  background: #fafcfe;
  min-width: 0;
}
.code-title {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex-wrap: wrap;
}
.code-title a {
  font-weight: 600;
  overflow-wrap: anywhere;
  line-height: 1.6;
}
.manual-code-value {
  overflow-wrap: anywhere;
  line-height: 1.6;
  font-family: monospace;
}
.code-state {
  font-size: 12px;
  color: #64748b;
  margin-left: auto;
}
.code-meta {
  display: flex;
  gap: 12px;
  align-items: center;
  flex-wrap: wrap;
  font-size: 12px;
  color: #64748b;
  margin: 8px 0 0;
}
.code-reference-card details {
  font-size: 12px;
  margin-top: 8px;
  color: #5f7086;
}
.code-reference-card summary {
  cursor: pointer;
}
.code-reference-card ul {
  max-height: 150px;
  overflow: auto;
  padding-left: 20px;
  line-height: 1.8;
}
.code-reference-card code {
  overflow-wrap: anywhere;
}
.linked-work {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
  font-size: 13px;
}
</style>
