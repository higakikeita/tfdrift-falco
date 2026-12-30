/**
 * Render a GitHub release body as safe HTML.
 *
 * The release body is untrusted input (anyone who can edit a release, or a
 * compromised release pipeline, controls it), so it must never reach
 * `dangerouslySetInnerHTML` unescaped. Strategy: escape the entire body
 * first, then re-introduce only our own fixed tags for headings and line
 * breaks. Because escaping happens first, raw HTML, event-handler
 * attributes (`onerror=...`), and `javascript:` URLs in the body are all
 * rendered as inert text. Links are intentionally not auto-generated.
 */

const HTML_ESCAPES: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
}

export function escapeHtml(text: string): string {
  return text.replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch])
}

const HEADING_CLASSES: Record<number, string> = {
  1: 'text-2xl font-bold text-white mt-8 mb-4',
  2: 'text-xl font-semibold text-white mt-6 mb-3',
  3: 'text-lg font-semibold text-white mt-4 mb-2',
}

export function renderReleaseBody(body: string | null | undefined): string {
  if (!body) {
    return 'No description provided'
  }

  const parts: string[] = []
  for (const rawLine of body.replace(/\r\n?/g, '\n').split('\n')) {
    const line = escapeHtml(rawLine)
    const heading = /^(#{1,3}) +(.+?)\s*$/.exec(line)
    if (heading) {
      const level = heading[1].length
      parts.push(`<h${level} class="${HEADING_CLASSES[level]}">${heading[2]}</h${level}>`)
    } else {
      parts.push(line)
    }
  }

  // Join with <br /> between text lines, but not after a heading block
  // (the heading's own margins already provide the spacing).
  let html = ''
  for (let i = 0; i < parts.length; i++) {
    if (i > 0 && !parts[i - 1].startsWith('<h')) {
      html += '<br />'
    }
    html += parts[i]
  }
  return html
}
