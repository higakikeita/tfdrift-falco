// Regression tests for release-body escaping (issue #354).
// No test framework is installed in website/, so this uses Node's built-in
// test runner and type stripping (Node >= 22.6 with --experimental-strip-types,
// unflagged in Node >= 23.6):
//   node --test lib/release-body.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { escapeHtml, renderReleaseBody } from './release-body.ts'

test('escapeHtml escapes all five special characters', () => {
  assert.equal(escapeHtml(`&<>"'`), '&amp;&lt;&gt;&quot;&#39;')
})

test('raw HTML in the body is rendered as inert text', () => {
  const html = renderReleaseBody('<script>alert(1)</script>')
  assert.ok(!html.includes('<script>'))
  assert.ok(html.includes('&lt;script&gt;alert(1)&lt;/script&gt;'))
})

test('event-handler attributes cannot break out', () => {
  const html = renderReleaseBody('<img src=x onerror="alert(1)">')
  assert.ok(!html.includes('<img'))
  assert.ok(!html.includes('onerror="'))
  assert.ok(html.includes('&lt;img src=x onerror=&quot;alert(1)&quot;&gt;'))
})

test('javascript: URLs are not turned into links', () => {
  const html = renderReleaseBody('[click](javascript:alert(1))')
  assert.ok(!html.includes('<a'))
  assert.ok(!html.includes('href='))
})

test('headings become closed heading tags with escaped content', () => {
  assert.equal(
    renderReleaseBody('# Title <b>x</b>'),
    '<h1 class="text-2xl font-bold text-white mt-8 mb-4">Title &lt;b&gt;x&lt;/b&gt;</h1>',
  )
  assert.ok(renderReleaseBody('## Sub').startsWith('<h2 '))
  assert.ok(renderReleaseBody('## Sub').endsWith('</h2>'))
  assert.ok(renderReleaseBody('### Sub-sub').endsWith('</h3>'))
})

test('four or more hashes stay plain text', () => {
  assert.equal(renderReleaseBody('#### deep'), '#### deep')
})

test('line breaks become <br /> between text lines', () => {
  assert.equal(renderReleaseBody('one\ntwo'), 'one<br />two')
  assert.equal(renderReleaseBody('one\r\ntwo'), 'one<br />two')
})

test('no <br /> is emitted right after a heading', () => {
  const html = renderReleaseBody('## Changes\n- fix')
  assert.ok(html.includes('</h2>- fix'))
})

test('empty body falls back to placeholder', () => {
  assert.equal(renderReleaseBody(''), 'No description provided')
  assert.equal(renderReleaseBody(null), 'No description provided')
  assert.equal(renderReleaseBody(undefined), 'No description provided')
})
