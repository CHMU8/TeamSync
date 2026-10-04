<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import AppIcon from '../../shared/AppIcon.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { errorMessage } from '../../shared/http'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { createAIConnection, listAIConnections, revokeAIConnection } from './api'
import type { AIAccessMode, AIConnectionToken } from './api'
import { connectionConfig, copyConnectionText } from './connection-config'
import type { AIClient } from './connection-config'

const tokens = ref<AIConnectionToken[]>([])
const loading = ref(true)
const error = ref('')
const saveError = ref('')
const copyNotice = ref('')
const saving = ref(false)
const revoking = ref(false)
const createOpen = ref(false)
const revokeTarget = ref<AIConnectionToken | null>(null)
const revokeOpen = computed({
  get: () => revokeTarget.value !== null,
  set: (open: boolean) => {
    if (!open && !revoking.value) revokeTarget.value = null
  },
})
const form = reactive({ name: '', accessMode: 'read' as AIAccessMode, expiresInDays: 30 })
const endpoint = ref('')
const client = ref<AIClient>('codex')
const config = computed(() => connectionConfig(client.value, endpoint.value))
const newSecret = ref('')
const newTokenId = ref('')
const activeCount = computed(() => tokens.value.filter((token) => token.status === 'ACTIVE').length)
useVisibleErrors(error, saveError)
let loadId = 0

async function load() {
  const current = ++loadId
  loading.value = true
  error.value = ''
  try {
    const result = await listAIConnections()
    if (current !== loadId) return
    tokens.value = result.items
    endpoint.value = new URL(result.mcpPath, result.publicUrl || window.location.origin).href
  } catch (cause) {
    if (current === loadId) error.value = errorMessage(cause)
  } finally {
    if (current === loadId) loading.value = false
  }
}

function openCreate() {
  Object.assign(form, { name: '', accessMode: 'read', expiresInDays: 30 })
  saveError.value = ''
  createOpen.value = true
}

function openRevoke(token: AIConnectionToken) {
  revokeTarget.value = token
  saveError.value = ''
}

async function create() {
  if (saving.value) return
  if (!form.name.trim()) {
    saveError.value = '请填写连接名称，方便识别正在使用的设备或工具'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    const result = await createAIConnection({ ...form, name: form.name.trim() })
    newSecret.value = result.secret
    newTokenId.value = result.token.id
    tokens.value = [result.token, ...tokens.value]
    copyNotice.value = ''
    createOpen.value = false
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}

async function revoke() {
  const selected = revokeTarget.value
  if (!selected || revoking.value) return
  revoking.value = true
  saveError.value = ''
  try {
    await revokeAIConnection(selected.id)
    if (newTokenId.value === selected.id) dismissSecret()
    tokens.value = tokens.value.map((token) =>
      token.id === selected.id ? { ...token, status: 'REVOKED' } : token,
    )
    revokeTarget.value = null
    await load()
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    revoking.value = false
  }
}

function dismissSecret() {
  newSecret.value = ''
  newTokenId.value = ''
}

async function copy(text: string, label: string) {
  copyNotice.value = ''
  try {
    await copyConnectionText(text)
    copyNotice.value = `${label}已复制`
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}

function dateLabel(value: string | null): string {
  if (!value) return '尚未使用'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}
const statusLabels = { ACTIVE: '有效', EXPIRED: '已过期', REVOKED: '已撤销', INVALIDATED: '密码变更后失效' }
const roleLabels: Record<string, string> = {
  PRODUCT: '产品',
  DESIGN: 'UI 设计',
  DEVELOPMENT: '研发',
  TEST: '测试',
  MANAGER: '研发经理',
}

onMounted(load)
onUnmounted(() => {
  loadId += 1
  dismissSecret()
})
</script>

<template>
  <section class="ai-connections">
    <div class="page-heading">
      <div>
        <span class="eyebrow">AI CONNECTIONS</span>
        <h1>AI 连接</h1>
        <p class="muted">在 Codex、Claude Code 等工具中查询待办、读取资料，并按授权创建和推进工作。</p>
      </div>
      <ElButton
        type="primary"
        size="large"
        :disabled="loading || !endpoint || activeCount >= 10"
        @click="openCreate"
      >
        <AppIcon name="plus" />创建连接令牌
      </ElButton>
    </div>

    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <p v-if="copyNotice" class="ai-copy-notice" role="status">{{ copyNotice }}</p>
    <ElSkeleton v-if="loading && !endpoint" :rows="6" animated class="state-card" />
    <ElButton v-if="error && !endpoint" @click="load">重新加载</ElButton>

    <div v-if="newSecret" class="detail-panel ai-secret-panel">
      <div class="ai-section-heading">
        <div>
          <h2>连接令牌已生成</h2>
          <p class="muted">
            完整令牌仅在此显示一次。将它保存到本机环境变量 TEAMSYNC_AI_TOKEN，供 AI 客户端读取。
          </p>
        </div>
        <ElButton text @click="dismissSecret">我已保存，隐藏令牌</ElButton>
      </div>
      <div class="ai-copy-row">
        <ElInput
          :model-value="newSecret"
          aria-label="新连接令牌"
          readonly
          type="password"
          show-password
          autocomplete="off"
        />
        <ElButton @click="copy(newSecret, '令牌')"><AppIcon name="copy" />复制令牌</ElButton>
      </div>
    </div>

    <div v-if="endpoint" class="ai-setup-grid">
      <div class="detail-panel ai-setup-panel">
        <h2>连接你的 AI 工具</h2>
        <p class="muted">使用下方 MCP 地址和自己的令牌。客户端所在电脑需要能够访问合拍。</p>
        <label class="ai-field-label" for="ai-mcp-endpoint">MCP 地址</label>
        <div class="ai-copy-row">
          <ElInput id="ai-mcp-endpoint" :model-value="endpoint" readonly />
          <ElButton @click="copy(endpoint, 'MCP 地址')">复制地址</ElButton>
        </div>
        <div class="ai-section-heading ai-config-heading">
          <SegmentedControl
            v-model="client"
            label="AI 客户端"
            :options="[
              { value: 'codex', label: 'Codex' },
              { value: 'claude', label: 'Claude Code' },
            ]"
          />
          <ElButton text @click="copy(config, '配置')"><AppIcon name="copy" />复制配置</ElButton>
        </div>
        <p class="ai-config-caption muted">
          {{ client === 'codex' ? '合并到 Codex 的 config.toml' : '合并到 Claude Code 的 .mcp.json' }}
        </p>
        <pre class="ai-config"><code>{{ config }}</code></pre>
        <p class="muted ai-config-note">
          配置通过环境变量读取令牌。设置后，从能够读取该变量的环境启动客户端；CLI 可从同一终端启动。
        </p>
      </div>
      <div class="detail-panel ai-examples">
        <span class="eyebrow">开始对话</span>
        <h2>把工作交代清楚</h2>
        <div class="ai-example">
          <AppIcon name="tasks" />
          <p>“我有哪些任务和资料待办需要处理？”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="link" />
          <p>“读取这个合拍链接，结合关联需求整理实现方案。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="plus" />
          <p>“在这个项目里创建一个登录异常 BUG。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="document" />
          <p>“把刚才的处理结果回填到任务评论。”</p>
        </div>
        <p class="muted">
          查询和操作始终受你的项目、子系统及角色权限约束。需要创建或修改工作项时，选择读写令牌。
        </p>
      </div>
    </div>

    <div v-if="endpoint" class="detail-panel ai-token-panel">
      <div class="ai-section-heading">
        <div>
          <h2>我的连接令牌</h2>
          <p class="muted">{{ activeCount }} / 10 个有效连接。改密、账号停用或撤销令牌后，连接将失效。</p>
        </div>
        <ElButton text :loading="loading" @click="load">刷新</ElButton>
      </div>
      <div class="table-scroll">
        <table v-if="tokens.length" class="data-table">
          <thead>
            <tr>
              <th>连接</th>
              <th>权限</th>
              <th>状态</th>
              <th>最近使用</th>
              <th>到期时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="token in tokens" :key="token.id">
              <td>
                <strong>{{ token.name }}</strong
                ><small class="ai-token-prefix">{{ token.tokenPrefix }}…</small>
              </td>
              <td>
                {{ token.canWrite ? '查询与写入' : '只读'
                }}<small v-if="roleLabels[token.activeRole]" class="ai-token-prefix">{{
                  roleLabels[token.activeRole]
                }}</small>
              </td>
              <td>
                <ElTag :type="token.status === 'ACTIVE' ? 'success' : 'info'" effect="light">{{
                  statusLabels[token.status]
                }}</ElTag>
              </td>
              <td>{{ dateLabel(token.lastUsedAt) }}</td>
              <td>{{ dateLabel(token.expiresAt) }}</td>
              <td>
                <ElButton
                  v-if="token.status === 'ACTIVE'"
                  text
                  type="danger"
                  :disabled="revoking"
                  :aria-label="`撤销 ${token.name}`"
                  @click="openRevoke(token)"
                  >撤销</ElButton
                ><span v-else class="muted">—</span>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-else class="ai-empty muted">还没有连接令牌。创建一个，即可让 AI 在你的权限范围内访问合拍。</p>
      </div>
    </div>

    <ElDialog
      v-model="createOpen"
      title="创建连接令牌"
      width="520px"
      :close-on-click-modal="!saving"
      :close-on-press-escape="!saving"
      :show-close="!saving"
    >
      <ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="create">
        <ElFormItem label="连接名称"
          ><ElInput
            v-model="form.name"
            aria-label="连接名称"
            placeholder="例如：工作电脑 Codex"
            :maxlength="80"
            :disabled="saving"
        /></ElFormItem>
        <ElFormItem label="访问权限">
          <SegmentedControl
            v-model="form.accessMode"
            label="访问权限"
            :options="[
              { value: 'read', label: '只读', disabled: saving },
              { value: 'read-write', label: '查询与写入', disabled: saving },
            ]"
          />
          <p class="muted ai-access-note">
            {{
              form.accessMode === 'read'
                ? '可以查询任务、待办和资料。'
                : '可以查询，并在现有权限内创建工作项、发表评论和推进状态。'
            }}
          </p>
        </ElFormItem>
        <ElFormItem label="有效期"
          ><ElSelect v-model="form.expiresInDays" aria-label="有效期" :disabled="saving"
            ><ElOption
              v-for="days in [7, 30, 90, 365]"
              :key="days"
              :label="`${days} 天`"
              :value="days" /></ElSelect
        ></ElFormItem>
      </ElForm>
      <template #footer
        ><ElButton :disabled="saving" @click="createOpen = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="create">生成令牌</ElButton></template
      >
    </ElDialog>

    <ElDialog
      v-model="revokeOpen"
      title="撤销连接令牌"
      width="460px"
      :close-on-click-modal="!revoking"
      :close-on-press-escape="!revoking"
      :show-close="!revoking"
    >
      <ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p>撤销“{{ revokeTarget?.name }}”后，使用此令牌的 AI 工具将立即失去访问权限。</p>
      <template #footer
        ><ElButton :disabled="revoking" @click="revokeTarget = null">取消</ElButton
        ><ElButton type="danger" :loading="revoking" @click="revoke">确认撤销</ElButton></template
      >
    </ElDialog>
  </section>
</template>

<style scoped>
.ai-connections h2 {
  margin: 0 0 8px;
  font-size: 18px;
}
.ai-setup-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.5fr) minmax(260px, 1fr);
  gap: 22px;
  margin-bottom: 24px;
}
.ai-setup-panel,
.ai-examples,
.ai-token-panel,
.ai-secret-panel {
  min-width: 0;
}
.ai-section-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}
.ai-section-heading p {
  margin: 0;
}
.ai-field-label {
  display: block;
  margin: 22px 0 8px;
  font-weight: 600;
}
.ai-copy-row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.ai-copy-row :deep(.el-input) {
  min-width: 0;
}
.ai-config-heading {
  margin: 24px 0 8px;
  flex-wrap: wrap;
}
.ai-config-caption {
  margin: 8px 0;
  font-size: 12px;
}
.ai-config {
  margin: 0;
  padding: 18px;
  border-radius: 12px;
  background: #f4f6fa;
  color: #334155;
  overflow-x: auto;
  font-size: 12px;
  line-height: 1.7;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.ai-config-note {
  margin-bottom: 0;
  font-size: 12px;
  line-height: 1.7;
}
.ai-example {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  padding: 12px 0;
  border-bottom: 1px solid #eef1f6;
}
.ai-example .app-icon {
  flex-shrink: 0;
  margin-top: 3px;
  color: #536b9b;
}
.ai-example p {
  margin: 0;
  line-height: 1.7;
}
.ai-examples > .muted {
  font-size: 13px;
  line-height: 1.8;
  margin: 20px 0 0;
}
.ai-token-prefix {
  display: block;
  color: #7b8595;
  margin-top: 5px;
  font-size: 12px;
}
.ai-token-panel .data-table {
  min-width: 740px;
}
.ai-token-panel .data-table td {
  vertical-align: middle;
}
.ai-secret-panel {
  margin-bottom: 24px;
  border-color: #b9d7ec;
  background: #f6fbff;
}
.ai-secret-panel .muted {
  font-size: 13px;
  line-height: 1.7;
}
.ai-copy-notice {
  color: #237747;
  font-size: 13px;
}
.ai-access-note {
  flex-basis: 100%;
  margin: 8px 0 0;
  font-size: 12px;
  line-height: 1.7;
}
.ai-empty {
  padding: 26px 0;
  text-align: center;
}
@media (max-width: 1000px) {
  .ai-setup-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (max-width: 600px) {
  .ai-section-heading {
    align-items: flex-start;
    flex-direction: column;
  }
  .ai-copy-row {
    align-items: stretch;
    flex-direction: column;
  }
  .ai-config {
    padding: 12px;
  }
}
</style>
