// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { memoriesApi } from '../lib/api/memories';
import { renderMarkdown, stripDuplicateLeadingHeading, stripYamlFrontmatter } from '../lib/components/thread/markdown';
import en from '../lib/i18n/en.json';
import zh from '../lib/i18n/zh.json';
import { lookup } from '../lib/i18n';

describe('memories frontend contract', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('exposes memory navigation and session summary distinction labels in both locales', () => {
    expect(lookup(zh, 'nav.memories')).toBe('记忆');
    expect(lookup(en, 'nav.memories')).toBe('Memories');
    expect(lookup(zh, 'memories.kindSessionSummary')).toBe('会话记忆摘要');
    expect(lookup(en, 'memories.kindSessionSummary')).toBe('Session memory summary');
  });

  it('renders untrusted memory markdown safely and strips file/javascript links under strictLinks', () => {
    const html = renderMarkdown(
      [
        '# Memory',
        '',
        '- [Resolved Topic](/memories/T-11111111-1111-4111-8111-111111111111)',
        '- [External](https://example.com/docs)',
        '- [Local File](file:///etc/passwd)',
        '- [Traversal](/memories/../web/settings)',
        '- [Bad JS](javascript:alert(1))',
        '',
        '<script>alert(1)</script><img src=x onerror=alert(2)>'
      ].join('\n'),
      { strictLinks: true }
    );

    expect(html).toContain('href="/memories/T-11111111-1111-4111-8111-111111111111"');
    expect(html).toContain('href="https://example.com/docs"');
    expect(html).not.toContain('file:///etc/passwd');
    expect(html).not.toContain('/memories/../web/settings');
    expect(html).not.toContain('href="javascript:');
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
  });

  it('strips leading YAML frontmatter so Claude memory metadata does not render as a heading', () => {
    const raw = '---\nname: Testing Ports\ndescription: Port rules\nmetadata:\n  type: project\n---\n\n# Testing Ports\n\nUse port 18080.\n';
    const stripped = stripYamlFrontmatter(raw);
    expect(stripped).toBe('# Testing Ports\n\nUse port 18080.\n');
    const html = renderMarkdown(stripped, { strictLinks: true });
    expect(html).toContain('<h1>Testing Ports</h1>');
    expect(html).not.toContain('<h2>');
  });

  it('strips a duplicate leading H1 heading when it matches the page title', () => {
    const body = '# Testing Ports\n\nUse port 18080.\n';
    expect(stripDuplicateLeadingHeading(body, 'Testing Ports')).toBe('Use port 18080.\n');
    expect(stripDuplicateLeadingHeading(body, 'Other Title')).toBe(body);

    const setext = 'Testing Ports\n=============\n\nUse port 18080.\n';
    expect(stripDuplicateLeadingHeading(setext, 'Testing Ports')).toBe('Use port 18080.\n');

    expect(lookup(zh, 'memories.copyMemoryId')).toBe('复制记忆 ID');
    expect(lookup(en, 'memories.copyMemoryId')).toBe('Copy memory ID');
  });

  it('builds correct query parameters for memoriesApi.list and detail', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      text: async () => JSON.stringify({ success: true, message: '', data: { memories: [], indexes: [], total: 0, page: 1, page_size: 20 } })
    });
    vi.stubGlobal('fetch', fetchMock);

    await memoriesApi.list({ search: 'port', repo: 'example/widget', provider: 'claude_code', page: 2, page_size: 10 });
    expect(fetchMock).toHaveBeenCalledWith(
      '/web/api/memories?search=port&repo=example%2Fwidget&provider=claude_code&page=2&page_size=10',
      expect.objectContaining({ method: 'GET', credentials: 'include' })
    );

    await memoriesApi.detail('T-abc', 'example/widget');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/web/api/memories/T-abc?repo=example%2Fwidget',
      expect.objectContaining({ method: 'GET', credentials: 'include' })
    );
  });
});
