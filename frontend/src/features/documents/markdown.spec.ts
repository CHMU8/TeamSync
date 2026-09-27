import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('Markdown preview', () => {
  it('renders headings, code and safe HTTPS links with source line anchors', () => {
    const result = renderMarkdown('# 标题\n\n[说明](https://example.org/docs) 与 `code`')
    expect(result).toContain('<h1 data-line="1">标题</h1>')
    expect(result).toContain('href="https://example.org/docs"')
    expect(result).toContain('<code>code</code>')
    expect(renderMarkdown('```js\nconst n = 1\n```')).toContain('data-line="1"')
  })
  it('treats raw HTML and unsafe links as text', () => {
    const result = renderMarkdown('<img src=x onerror=alert(1)>\n\n[执行](javascript:alert(1))')
    expect(result).not.toContain('<img')
    expect(result).not.toContain('href="javascript:')
    expect(result).toContain('&lt;img')
  })
  it('renders formulas and authenticated images without allowing data URLs or scripts', () => {
    const source =
      '公式 $E=mc^2$\n\n![截图](/api/v1/projects/p/work-items/w/attachments/a/preview)\n\n![危险](data:image/svg+xml,%3Csvg%20onload=alert(1)%3E)'
    const result = renderMarkdown(source)
    expect(result).toContain('class="katex"')
    expect(result).toContain('src="/api/v1/projects/p/work-items/w/attachments/a/preview"')
    expect(result).not.toContain('src="data:')
    expect(result).not.toContain('<svg')
    expect(result).toContain('![危险]')
  })
  it('renders block equations without trusting links embedded in LaTeX', () => {
    const block = renderMarkdown('$$\n\\frac{1}{2}\n$$')
    expect(block).toContain('katex-display')
    const unsafe = renderMarkdown('$\\href{javascript:alert(1)}{执行}$')
    expect(unsafe).not.toContain('href="javascript:')
    expect(unsafe).not.toContain('<script')
  })
})
