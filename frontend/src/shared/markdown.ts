import MarkdownIt from 'markdown-it'
import { katex } from '@mdit/plugin-katex'
import DOMPurify from 'dompurify'
import 'katex/dist/katex.min.css'

const markdown = new MarkdownIt({ html: false, linkify: true, breaks: true })
markdown.use(katex, { delimiters: 'all', output: 'html', trust: false, throwOnError: false })

for (const name of [
  'paragraph_open',
  'heading_open',
  'blockquote_open',
  'bullet_list_open',
  'ordered_list_open',
  'list_item_open',
]) {
  markdown.renderer.rules[name] = (tokens, index, options, _environment, renderer) => {
    const token = tokens[index]
    if (token?.map) token.attrSet('data-line', String(token.map[0] + 1))
    return renderer.renderToken(tokens, index, options)
  }
}
for (const name of ['fence', 'code_block']) {
  const original = markdown.renderer.rules[name]
  markdown.renderer.rules[name] = (tokens, index, options, environment, renderer) => {
    const html = original
      ? original(tokens, index, options, environment, renderer)
      : renderer.renderToken(tokens, index, options)
    const line = tokens[index]?.map?.[0]
    return line === undefined ? html : `<div data-line="${line + 1}">${html}</div>`
  }
}

function safeUrl(value: string, image: boolean): string | null {
  try {
    const target = new URL(value, window.location.origin)
    if (target.username || target.password) return null
    if (target.origin === window.location.origin && target.pathname.startsWith('/api/v1/'))
      return target.pathname + target.search
    if (target.origin === window.location.origin && !image)
      return target.pathname + target.search + target.hash
    if (target.protocol === 'https:' || (!image && target.protocol === 'http:')) return target.href
    return null
  } catch {
    return null
  }
}

markdown.validateLink = (url) => safeUrl(url, false) !== null
markdown.renderer.rules.link_open = (tokens, index, options, _environment, renderer) => {
  const token = tokens[index]
  const href = String(token?.attrGet('href') || '')
  if (token && /^https?:/i.test(href)) {
    token.attrSet('target', '_blank')
    token.attrSet('rel', 'noopener noreferrer')
  }
  return renderer.renderToken(tokens, index, options)
}
markdown.renderer.rules.image = (tokens, index) => {
  const token = tokens[index]
  const alt = markdown.utils.escapeHtml(token?.content || '')
  const src = safeUrl(String(token?.attrGet('src') || ''), true)
  if (!src) return alt
  return `<img src="${markdown.utils.escapeHtml(src)}" alt="${alt}" loading="lazy" referrerpolicy="no-referrer">`
}

export function renderMarkdown(source: string): string {
  if (!source.trim()) return '<p class="muted">暂无正文</p>'
  return DOMPurify.sanitize(markdown.render(source), {
    USE_PROFILES: { html: true },
    ADD_ATTR: ['data-line', 'target', 'rel', 'loading', 'referrerpolicy'],
  })
}
