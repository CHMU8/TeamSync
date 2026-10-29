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
import { useAuthStore } from '../auth/store'
import { createAIConnection, listAIConnections, revokeAIConnection } from './api'
import type { AIAccessMode, AIConnectionToken } from './api'
import {
  codexRegistrationCommand,
  connectionConfig,
  copyConnectionText,
  macDesktopEnvironmentCommand,
  tokenEnvironmentCommand,
} from './connection-config'
import type { AIClient } from './connection-config'
import { checkAIConnection } from './connection-check'
import type { ConnectionCheckResult, ConnectionCheckStep } from './connection-check'

const auth = useAuthStore()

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
const surface = ref<'desktop' | 'cli'>('desktop')
const config = computed(() => connectionConfig(client.value, endpoint.value))
const newSecret = ref('')
const newTokenId = ref('')
const activeCount = computed(() => tokens.value.filter((token) => token.status === 'ACTIVE').length)
const creationIdentity = ref({ id: '', name: '', username: '', role: '' })
const diagnosticToken = ref('')
const diagnosing = ref(false)
const diagnosticError = ref('')
const diagnosticResult = ref<ConnectionCheckResult | null>(null)
const passedSteps = ref<ConnectionCheckStep[]>([])
const diagnosticSteps: { key: ConnectionCheckStep; label: string }[] = [
  { key: 'handshake', label: 'MCP 握手' },
  { key: 'tools', label: '发现工具' },
  { key: 'identity', label: '读取账号与权限' },
]
let checkController: AbortController | undefined
const diagnosticAddress = new URL('/mcp', window.location.origin).href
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
  creationIdentity.value = {
    id: auth.user?.id || '',
    name: auth.user?.displayName || '',
    username: auth.user?.username || '',
    role: auth.user?.activeRole || '',
  }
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
  if (
    creationIdentity.value.id !== auth.user?.id ||
    creationIdentity.value.role !== (auth.user?.activeRole || '')
  ) {
    saveError.value = '当前账号或角色已变化，请关闭后重新创建连接'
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
  ALL: '管理员 · 全部角色',
  PRODUCT: '产品',
  DESIGN: 'UI 设计',
  DEVELOPMENT: '研发',
  TEST: '测试',
  MANAGER: '研发经理',
}
const roleLabel = (role: string) => roleLabels[role] || '按项目授权角色'
async function diagnose(useNew = false) {
  if (diagnosing.value) return
  const secret = (useNew ? newSecret.value : diagnosticToken.value).trim()
  diagnosticToken.value = ''
  diagnosticError.value = ''
  diagnosticResult.value = null
  passedSteps.value = []
  if (!secret) {
    diagnosticError.value = '请粘贴要检测的完整令牌，或使用刚生成的令牌'
    return
  }
  diagnosing.value = true
  const controller = new AbortController()
  checkController = controller
  const timer = globalThis.setTimeout(() => controller.abort(), 15_000)
  try {
    const result = await checkAIConnection(secret, controller.signal, (step) => {
      if (!controller.signal.aborted) passedSteps.value = [...passedSteps.value, step]
    })
    if (checkController === controller && !controller.signal.aborted) {
      diagnosticResult.value = result
      void load()
    }
  } catch (cause) {
    if (checkController === controller) diagnosticError.value = errorMessage(cause)
  } finally {
    globalThis.clearTimeout(timer)
    if (checkController === controller) {
      diagnosing.value = false
      checkController = undefined
    }
  }
}

onMounted(load)
onUnmounted(() => {
  loadId += 1
  const controller = checkController
  checkController = undefined
  controller?.abort()
  diagnosticToken.value = ''
  dismissSecret()
})
</script>

<template>
  <section class="ai-connections">
    <div class="page-heading">
      <div>
        <span class="eyebrow">MCP CONNECTIONS</span>
        <h1>MCP连接</h1>
        <p class="muted">
          在 Codex、Claude Code 等工具中管理工作、资料附件、计划工时和连接令牌，按本人权限完成平台操作。
        </p>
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
    <ol class="ai-onboarding" aria-label="AI 接入步骤">
      <li><strong>1 · 创建个人令牌</strong><span>确认账号、角色、读写范围和有效期。</span></li>
      <li><strong>2 · 配置客户端</strong><span>复制地址和配置，让客户端读取令牌。</span></li>
      <li><strong>3 · 核验连接</strong><span>先完成本页自检，再在客户端查询当前账号。</span></li>
    </ol>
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
        <ElButton :loading="diagnosing" @click="diagnose(true)">使用新令牌自检</ElButton>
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
        <SegmentedControl
          v-if="client === 'codex'"
          v-model="surface"
          label="Codex 使用方式"
          :options="[
            { value: 'desktop', label: '桌面客户端' },
            { value: 'cli', label: '命令行 / IDE' },
          ]"
        />
        <ol v-if="client === 'codex' && surface === 'desktop'" class="ai-setup-steps">
          <li>
            打开客户端设置 → MCP servers → Add server，名称填写 teamsync，类型选择 Streamable
            HTTP，填入上方地址。
          </li>
          <li>
            把上方配置合并到用户级 <code>~/.codex/config.toml</code>，并让桌面进程读取
            <code>TEAMSYNC_AI_TOKEN</code>。
          </li>
          <li>
            保存后在 MCP 列表重新连接；在对话中输入 <code>/mcp</code>，确认 teamsync
            可用，再询问“读取我的合拍账号和待办”。
          </li>
        </ol>
        <div v-else-if="client === 'codex'" class="ai-cli-guide">
          <p>在启动客户端的同一终端设置令牌，再注册连接：</p>
          <pre class="ai-config"><code>{{ tokenEnvironmentCommand }}
{{ codexRegistrationCommand(endpoint) }}
codex</code></pre>
          <p class="muted">上述环境变量输入适用于 macOS / Linux 的 Bash 或 Zsh；令牌不会写入命令历史。</p>
        </div>
        <ol v-else class="ai-setup-steps">
          <li>把上方配置合并到项目 <code>.mcp.json</code>；令牌仍通过环境变量读取。</li>
          <li>在已设置 <code>TEAMSYNC_AI_TOKEN</code> 的终端启动 Claude Code。</li>
          <li>使用 <code>/mcp</code> 检查 teamsync，再查询当前合拍账号。</li>
        </ol>
        <details class="ai-environment-help">
          <summary>让桌面客户端读取环境变量</summary>
          <p>
            <strong>macOS：</strong>在终端执行下方命令，粘贴令牌后回车。完全退出桌面客户端，再从 Dock
            或启动台打开；此设置用于当前登录会话。
          </p>
          <pre class="ai-config"><code>{{ macDesktopEnvironmentCommand }}</code></pre>
          <p>
            <strong>Windows：</strong>搜索“编辑账户的环境变量”，新建用户变量
            <code>TEAMSYNC_AI_TOKEN</code>，值填写令牌；重新登录系统后打开客户端。
          </p>
          <p>
            <strong>Linux：</strong>在终端设置并导出 <code>TEAMSYNC_AI_TOKEN</code>，从同一终端启动桌面程序。
          </p>
          <p class="muted">
            终端中的 export 不会更新已经运行的桌面进程；仅刷新合拍网页不会改变客户端的环境。
          </p>
        </details>
        <p v-if="client === 'codex'" class="muted">
          <a href="https://learn.chatgpt.com/docs/extend/mcp" target="_blank" rel="noopener noreferrer"
            >OpenAI 官方 MCP 配置说明</a
          >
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
        <div class="ai-example">
          <AppIcon name="document" />
          <p>“把这份 PDF 上传到资料草稿，保存后给我链接。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="tasks" />
          <p>“给我今天负责的这项任务填写 2.5 小时计划工时，先保存草稿。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="link" />
          <p>“查看我的连接令牌，撤销已经不用的那个连接。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="document" />
          <p>“生成我本周的周报草稿，每项保留合拍编号和来源链接；没有记录的测试结果标为待确认。”</p>
        </div>
        <div class="ai-example">
          <AppIcon name="document" />
          <p>“按这个交付版本链接生成说明草稿，列出已登记内容、未通过检查和固定资料；先给我审阅。”</p>
        </div>
        <p class="muted">
          查询和操作始终受你的项目、子系统及角色权限约束。写入、上传、发布和令牌管理需要读写令牌。 可让 AI
          查询平台操作目录，查看当前服务支持的功能和参数。
        </p>
      </div>
    </div>

    <div v-if="endpoint" class="detail-panel ai-diagnostics">
      <h2>连接自检</h2>
      <p class="muted">检测当前合拍实例的握手、工具发现和真实令牌身份。这里只执行读取操作。</p>
      <p class="ai-check-address">
        本次检测地址：<code>{{ diagnosticAddress }}</code>
      </p>
      <div class="ai-copy-row">
        <ElInput
          v-model="diagnosticToken"
          type="password"
          show-password
          aria-label="待检测的完整令牌"
          placeholder="粘贴完整令牌，检测开始后自动清空"
          autocomplete="off"
          :disabled="diagnosing"
        />
        <ElButton type="primary" :loading="diagnosing" @click="diagnose(false)">开始自检</ElButton>
      </div>
      <ol class="ai-check-steps" aria-live="polite">
        <li
          v-for="step in diagnosticSteps"
          :key="step.key"
          :class="{
            passed: passedSteps.includes(step.key),
            failed: !!diagnosticError && diagnosticSteps[passedSteps.length]?.key === step.key,
          }"
        >
          <span>{{
            passedSteps.includes(step.key)
              ? '✓'
              : diagnosticError && diagnosticSteps[passedSteps.length]?.key === step.key
                ? '×'
                : '○'
          }}</span
          >{{ step.label }}
        </li>
      </ol>
      <ElAlert v-if="diagnosticError" :title="diagnosticError" type="error" :closable="false" show-icon />
      <div v-if="diagnosticResult" class="ai-check-result" role="status">
        <strong>自检通过 · {{ diagnosticResult.toolCount }} 个可用工具</strong>
        <p>
          {{ diagnosticResult.displayName }}（{{ diagnosticResult.username }}） ·
          {{ roleLabel(diagnosticResult.activeRole) }} ·
          {{ diagnosticResult.canWrite ? '查询与写入' : '只读' }}
        </p>
        <p>连接：{{ diagnosticResult.tokenName }} · 到期：{{ dateLabel(diagnosticResult.expiresAt) }}</p>
        <ElAlert
          v-if="diagnosticResult.userId !== auth.user?.id"
          title="此令牌属于另一账号，请确认这是你要连接的身份"
          type="warning"
          :closable="false"
        />
      </div>
      <p class="muted">
        浏览器自检不代表桌面客户端已连接。请在客户端使用上方 MCP
        地址，再执行一次账号或待办查询；内网地址需要客户端能够访问。
      </p>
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
                }}<small class="ai-token-prefix">{{ roleLabel(token.activeRole) }}</small>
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
      <div class="ai-create-scope" aria-label="本次连接身份与范围">
        <strong>{{ creationIdentity.name }}（{{ creationIdentity.username }}）</strong>
        <p>
          角色：{{ roleLabel(creationIdentity.role) }} · 权限：{{
            form.accessMode === 'read' ? '只读' : '查询与写入'
          }}
          · 有效期：{{ form.expiresInDays }} 天
        </p>
        <p class="muted">
          连接只可访问此账号获授权的项目和子系统。管理员令牌绑定创建时的角色，之后切换网页角色不会改变它。
        </p>
      </div>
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
.ai-onboarding {
  list-style: none;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  padding: 0;
  margin: 0 0 24px;
}
.ai-onboarding li {
  display: flex;
  flex-direction: column;
  gap: 8px;
  background: #f1f5fc;
  border: 1px solid #dce6f4;
  padding: 16px;
  border-radius: 12px;
}
.ai-onboarding strong {
  font-size: 14px;
  color: #35577f;
}
.ai-onboarding span,
.ai-setup-steps,
.ai-environment-help {
  font-size: 13px;
  line-height: 1.8;
  color: #66758b;
}
.ai-setup-steps {
  padding-left: 22px;
}
.ai-setup-steps li {
  margin: 9px 0;
}
.ai-environment-help {
  padding: 12px 14px;
  background: #f7f9fc;
  border: 1px solid #e1e7f0;
  border-radius: 9px;
  margin-top: 16px;
}
.ai-environment-help summary {
  cursor: pointer;
  font-weight: 600;
  color: #465b78;
}
.ai-diagnostics {
  margin-bottom: 24px;
}
.ai-check-address {
  color: #708098;
  font-size: 12px;
  overflow-wrap: anywhere;
}
.ai-check-steps {
  display: flex;
  gap: 24px;
  flex-wrap: wrap;
  list-style: none;
  padding: 0;
  margin: 20px 0;
}
.ai-check-steps li {
  display: flex;
  gap: 7px;
  align-items: center;
  color: #8896a8;
  font-size: 13px;
}
.ai-check-steps li.passed {
  color: #28764d;
}
.ai-check-steps li.failed {
  color: #b63c41;
}
.ai-check-result {
  padding: 16px;
  border: 1px solid #b9ddc8;
  border-radius: 10px;
  background: #f3fbf6;
  font-size: 13px;
  color: #286046;
}
.ai-create-scope {
  padding: 14px;
  margin-bottom: 18px;
  border-radius: 10px;
  background: #f2f6fd;
  border: 1px solid #d9e4f2;
}
.ai-create-scope p {
  font-size: 13px;
  margin: 8px 0 0;
  line-height: 1.7;
}
@media (max-width: 760px) {
  .ai-onboarding {
    grid-template-columns: 1fr;
    gap: 8px;
  }
  .ai-onboarding li {
    padding: 12px 14px;
  }
}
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
