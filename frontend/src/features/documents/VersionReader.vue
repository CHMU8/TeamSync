<script setup lang="ts">
import { computed } from 'vue'
import { ElButton, ElTag } from 'element-plus'
import { attachmentPreviewUrl, attachmentUrl, openApiUrl } from './api'
import type { DocumentType, Version } from './api'
import { renderMarkdown } from './markdown'

const props = defineProps<{ version: Version; type: DocumentType; projectId: string; documentId: string }>()
const emit = defineEmits<{ lineSelected: [line: number] }>()
const html = computed(() => renderMarkdown(props.version.body))
const formattedContract = computed(() => {
  if (!props.version.openapiJson) return ''
  try {
    return JSON.stringify(JSON.parse(props.version.openapiJson), null, 2)
  } catch {
    return props.version.openapiJson
  }
})
function chooseLine(event: MouseEvent) {
  const line = (event.target as Element)?.closest<HTMLElement>('[data-line]')?.dataset.line
  if (line) emit('lineSelected', Number(line))
}
</script>
<template>
  <article class="detail-panel section-panel">
    <div class="section-title">
      <div>
        <span class="eyebrow">正式版本 {{ version.versionLabel }}</span>
        <h2>{{ version.title }}</h2>
        <div
          class="muted markdown-preview rich-content document-lead"
          v-html="renderMarkdown(version.summary || '暂无摘要')"
        ></div>
      </div>
      <ElTag effect="plain">{{ new Date(version.publishedAt).toLocaleString('zh-CN') }}</ElTag>
    </div>
    <div class="version-note">
      <strong>本次变更：</strong>
      <div class="markdown-preview rich-content" v-html="renderMarkdown(version.changeSummary)"></div>
    </div>
    <div v-if="version.linkUrl" class="external-link-box">
      <div>
        <ElTag :type="version.linkKind === 'LIVE' ? 'warning' : 'success'" effect="plain">{{
          version.linkKind === 'LIVE' ? '实时外链' : '固定外链'
        }}</ElTag>
        <p class="muted">
          {{
            version.linkKind === 'LIVE'
              ? '外部页面可能继续变化；下方发布记录与附件对应本版本。'
              : '此链接由发布者标记为固定版本，实际内容由外部工具管理。'
          }}
        </p>
      </div>
      <a :href="version.linkUrl" target="_blank" rel="noopener noreferrer"
        ><ElButton type="primary" plain>打开外部链接 ↗</ElButton></a
      >
    </div>
    <div class="markdown-preview" v-html="html" @click="chooseLine"></div>
    <section v-if="version.openapiJson" class="version-section">
      <div class="section-title">
        <h3>OpenAPI 契约</h3>
        <a :href="openApiUrl(projectId, documentId, version.id)"><ElButton>导出 JSON</ElButton></a>
      </div>
      <pre class="contract-preview">{{ formattedContract }}</pre>
    </section>
    <section v-if="version.attachments.length" class="version-section">
      <h3>本版本附件</h3>
      <div
        v-if="version.attachments.some((item) => item.mimeType.startsWith('image/'))"
        class="image-preview-grid"
      >
        <a
          v-for="attachment in version.attachments.filter((item) => item.mimeType.startsWith('image/'))"
          :key="attachment.id"
          :href="attachmentUrl(projectId, documentId, attachment.id)"
          class="image-preview-card"
          ><img
            :src="attachmentPreviewUrl(projectId, documentId, attachment.id)"
            :alt="attachment.fileName"
            loading="lazy"
          /><span>{{ attachment.fileName }} · 下载原图</span></a
        >
      </div>
      <div class="attachment-list">
        <a
          v-for="attachment in version.attachments"
          :key="attachment.id"
          :href="attachmentUrl(projectId, documentId, attachment.id)"
          class="attachment-link"
          ><strong>{{ attachment.fileName }}</strong
          ><span>{{ Math.ceil(attachment.byteSize / 1024) }} KiB · 下载</span></a
        >
      </div>
    </section>
    <p v-if="type === 'PROTOTYPE' || type === 'UI'" class="field-help">
      图片与 PDF 通过鉴权下载；HTML/ZIP 原型托管未在此页面执行。
    </p>
  </article>
</template>
