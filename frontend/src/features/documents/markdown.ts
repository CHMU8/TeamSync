const escapeHtml = (value: string) =>
  value.replace(
    /[&<>"']/g,
    (char) =>
      ({
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;',
      })[char] || char,
  )

function link(url: string, label: string): string | null {
  try {
    const target = new URL(url)
    if (!['http:', 'https:'].includes(target.protocol) || target.username || target.password) return null
    return `<a href="${escapeHtml(target.href)}" target="_blank" rel="noopener noreferrer">${escapeHtml(label)}</a>`
  } catch {
    return null
  }
}
function inline(source: string): string {
  const token = /`([^`]+)`|\[([^\]]+)\]\(([^\s)]+)\)|\*\*([^*]+)\*\*/g
  let html = ''
  let cursor = 0
  for (const match of source.matchAll(token)) {
    const index = match.index || 0
    html += escapeHtml(source.slice(cursor, index))
    if (match[1]) html += `<code>${escapeHtml(match[1])}</code>`
    else if (match[2] && match[3]) html += link(match[3], match[2]) || escapeHtml(match[0])
    else if (match[4]) html += `<strong>${escapeHtml(match[4])}</strong>`
    cursor = index + match[0].length
  }
  return html + escapeHtml(source.slice(cursor))
}

export function renderMarkdown(source: string): string {
  if (!source.trim()) return '<p class="muted">暂无正文</p>'
  const lines = source.replace(/\r\n?/g, '\n').split('\n')
  const html: string[] = []
  let paragraph: string[] = []
  let paragraphLine = 1
  let list: string[] = []
  let listLine = 1
  let code: string[] | null = null
  let codeLine = 1
  const flushParagraph = () => {
    if (paragraph.length) html.push(`<p data-line="${paragraphLine}">${inline(paragraph.join(' '))}</p>`)
    paragraph = []
  }
  const flushList = () => {
    if (list.length) html.push(`<ul data-line="${listLine}">${list.join('')}</ul>`)
    list = []
  }
  for (const [index, line] of lines.entries()) {
    const number = index + 1
    if (line.startsWith('```')) {
      flushParagraph()
      flushList()
      if (code) {
        html.push(`<pre data-line="${codeLine}"><code>${escapeHtml(code.join('\n'))}</code></pre>`)
        code = null
      } else {
        code = []
        codeLine = number
      }
      continue
    }
    if (code) {
      code.push(line)
      continue
    }
    if (!line.trim()) {
      flushParagraph()
      flushList()
      continue
    }
    const heading = /^(#{1,4})\s+(.+)$/.exec(line)
    if (heading) {
      flushParagraph()
      flushList()
      const level = heading[1]!.length
      html.push(`<h${level} data-line="${number}">${inline(heading[2]!)}</h${level}>`)
      continue
    }
    const item = /^\s*[-*]\s+(.+)$/.exec(line)
    if (item) {
      flushParagraph()
      if (!list.length) listLine = number
      list.push(`<li data-line="${number}">${inline(item[1]!)}</li>`)
      continue
    }
    if (line.startsWith('> ')) {
      flushParagraph()
      flushList()
      html.push(`<blockquote data-line="${number}">${inline(line.slice(2))}</blockquote>`)
      continue
    }
    flushList()
    if (!paragraph.length) paragraphLine = number
    paragraph.push(line.trim())
  }
  flushParagraph()
  flushList()
  if (code) html.push(`<pre data-line="${codeLine}"><code>${escapeHtml(code.join('\n'))}</code></pre>`)
  return html.join('\n')
}
