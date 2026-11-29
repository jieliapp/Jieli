// @vitest-environment jsdom
// @ts-expect-error Vitest resolves `svelte` to the server entry; jsdom needs the client mount API.
import { mount, unmount } from '../../node_modules/svelte/src/index-client.js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ThreadPage from '../routes/threads/[id]/+page.svelte';
import type { ThreadDetail } from '../lib/api/types';

const apiMocks = vi.hoisted(() => ({
  page: vi.fn()
}));

// @ts-expect-error Vitest resolves `svelte` to the server entry; page onMount needs the client runtime.
vi.mock('svelte', async () => await import('../../node_modules/svelte/src/index-client.js'));

vi.mock('$app/stores', () => ({
  page: {
    subscribe(run: (value: { params: { id: string } }) => void) {
      run({ params: { id: 'T-browser-title' } });
      return () => {};
    }
  }
}));

vi.mock('$lib/api/threads', () => ({
  threadsApi: {
    page: apiMocks.page
  }
}));

function makeThread(): ThreadDetail {
  return {
    id: 1,
    provider: 'amp',
    provider_thread_id: 'T-browser-title',
    title: 'Fix browser tab title',
    visibility: 'private',
    message_count: 0,
    lines_added: 0,
    lines_removed: 0,
    files_changed: 0,
    labels: [],
    archived: false,
    created_at: '2026-09-06T00:00:00Z',
    updated_at: '2026-09-06T00:00:00Z',
    messages: []
  };
}

describe('thread detail browser title', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        observe() {}
        disconnect() {}
      }
    );
  });

  afterEach(() => {
    document.body.innerHTML = '';
    document.title = '';
    apiMocks.page.mockReset();
    vi.unstubAllGlobals();
  });

  it('uses the loaded thread title in the browser tab', async () => {
    apiMocks.page.mockResolvedValue({ thread: makeThread(), entries: [], next_after: null, revision: 'first' });
    const component = mount(ThreadPage, { target: document.body });

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain('Fix browser tab title');
      expect(document.title).toBe('Fix browser tab title · Jieli');
    });

    unmount(component);
  });

  it('stops filling a collapsed transcript at three batches and retries from the last successful cursor', async () => {
    const page = (start: number, last: boolean) => ({
      thread: start === 0 ? makeThread() : undefined,
      entries: [{ position: start, message: { role: 'assistant', content: `batch ${start}` } }],
      next_after: last ? null : start,
      revision: 'first'
    });
    apiMocks.page.mockResolvedValueOnce(page(0, false)).mockResolvedValueOnce(page(1, false))
      .mockResolvedValueOnce(page(2, false)).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(page(3, true));
    const component = mount(ThreadPage, { target: document.body });
    const button = (text: string) => [...document.querySelectorAll('button')].find((element) => element.textContent?.trim() === text);
    try {
      await vi.waitFor(() => expect(button('Load more messages')?.disabled).toBe(false));
      expect(apiMocks.page).toHaveBeenCalledTimes(3);
      button('Load more messages')?.click();
      await vi.waitFor(() => expect(button('Retry')).toBeDefined());
      button('Retry')?.click();
      await vi.waitFor(() => expect(document.body.textContent).toContain('batch 3'));
      expect(apiMocks.page.mock.calls.slice(-2).map((call) => call[1])).toEqual([2, 2]);
      expect(button('Load more messages')).toBeUndefined();
    } finally { unmount(component); }
  });
});
