import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('Markdown preview', () => {
  it('renders headings, code and safe HTTPS links with source line anchors', () => {
    const result = renderMarkdown('# 标题\n\n[说明](https://example.org/docs) 与 `code`')
    expect(result).toContain('<h1 data-line="1">标题</h1>')
    expect(result).toContain('href="https://example.org/docs"')
    expect(result).toContain('<code>code</code>')
  })
  it('treats raw HTML and unsafe links as text', () => {
    const result = renderMarkdown('<img src=x onerror=alert(1)>\n\n[执行](javascript:alert(1))')
    expect(result).not.toContain('<img')
    expect(result).not.toContain('href="javascript:')
    expect(result).toContain('&lt;img')
  })
})
