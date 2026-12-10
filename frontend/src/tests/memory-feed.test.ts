// @vitest-environment jsdom
import { expect, it, vi } from 'vitest';
// @ts-expect-error jsdom needs the Svelte client runtime
import { mount, unmount } from '../../node_modules/svelte/src/index-client.js';
import MemoryFeed from '../routes/memories/+page.svelte';

// @ts-expect-error onMount must use the client runtime in jsdom
vi.mock('svelte', async () => await import('../../node_modules/svelte/src/index-client.js'));
const list = vi.hoisted(() => vi.fn());
vi.mock('$lib/api/memories', () => ({ memoriesApi: { list, facets: async () => ({}) } }));

it('filters by kind dropdown, lists indexes uniformly by default, and guards against stale pagination', async () => {
  let loadMore: () => void = () => {};
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: (entries: { isIntersecting: boolean }[]) => void) { loadMore = () => callback([{ isIntersecting: true }]); }
    observe() {} disconnect() {}
  });
  const row = (name: string, kind: 'topic' | 'session_summary' | 'index' = 'topic') => ({
    public_id: name,
    title: name,
    relative_path: `${name}.md`,
    repo: 'a/b',
    provider: 'codex',
    kind
  });
  let finishOld: () => void = () => {};
  list.mockImplementation(async ({ search, kind, page, include_index }) => {
    if (!search && !kind && page === 2) await new Promise<void>(resolve => { finishOld = resolve; });
    if (kind === 'index') {
      return { memories: [row('index-only', 'index')], indexes: [], total: 1, page_size: 20, page };
    }
    if (kind === 'session_summary') {
      return { memories: [row('summary-only', 'session_summary')], indexes: [], total: 1, page_size: 20, page };
    }
    const topic = row(`${search || 'old'}-${page}`);
    const index = row('index', 'index');
    return { memories: include_index ? [topic, index] : [topic], indexes: [index], total: 3, page_size: 1, page };
  });
  const component = mount(MemoryFeed, { target: document.body });
  try {
    // Under "All types", indexes appear in the unified list (include_index: true)
    await vi.waitFor(() => expect(document.querySelector('.list a[href="/memories/index"]')).not.toBeNull());
    expect(document.querySelector('details')).toBeNull();

    // Race-condition check: obsolete page 2 must not overwrite a fresh search
    loadMore();
    const input = document.querySelector('input')!;
    input.value = 'fresh'; input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/fresh-1"]')).not.toBeNull());
    finishOld();
    loadMore();
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/fresh-2"]')).not.toBeNull());
    expect(document.querySelector('a[href="/memories/old-2"]')).toBeNull();

    // Open the 3rd dropdown (kind filter) and select "Session memory summary"
    const triggers = document.querySelectorAll<HTMLButtonElement>('.toolbar .dropdown .trigger');
    expect(triggers.length).toBe(3);
    triggers[2].click();
    await vi.waitFor(() => expect(document.querySelectorAll('.dropdown .option').length).toBe(4));
    const options = Array.from(document.querySelectorAll<HTMLButtonElement>('.dropdown .option'));
    options[2].click(); // session_summary
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/summary-only"]')).not.toBeNull());

    // Select "Memory index"
    triggers[2].click();
    await vi.waitFor(() => expect(document.querySelectorAll('.dropdown .option').length).toBe(4));
    Array.from(document.querySelectorAll<HTMLButtonElement>('.dropdown .option'))[3].click();
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/index-only"]')).not.toBeNull());

    // Select "All types" again
    triggers[2].click();
    await vi.waitFor(() => expect(document.querySelectorAll('.dropdown .option').length).toBe(4));
    Array.from(document.querySelectorAll<HTMLButtonElement>('.dropdown .option'))[0].click();
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/fresh-1"]')).not.toBeNull());
  } finally {
    finishOld(); await unmount(component); vi.unstubAllGlobals();
  }
});
