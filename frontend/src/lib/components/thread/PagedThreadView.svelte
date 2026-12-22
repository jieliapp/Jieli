<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte';
  import type { ThreadDetail, TranscriptEntry, TranscriptPage } from '$lib/api/types';
  import { ApiError } from '$lib/api/client';
  import { threadsApi } from '$lib/api/threads';
  import { t } from '$lib/stores/locale';
  import ThreadView from './ThreadView.svelte';
  import type { UserAnchor } from './normalize';

  let { thread, first, resource, editableTitle, ontitlechange, titleAction }: {
    thread: ThreadDetail; first: TranscriptPage; resource: string; editableTitle?: boolean;
    ontitlechange?: (title: string) => Promise<void>; titleAction?: Snippet;
  } = $props();
  let entries = $state.raw<TranscriptEntry[]>(untrack(() => first.entries));
  let before = $state(untrack(() => first.prev_before));
  let after = $state(untrack(() => first.next_after));
  let navigation = $state.raw<UserAnchor[]>([]);
  const lifetime = new AbortController();
  let reader = new AbortController();
  let pendingEnd = $state(false);
  let busy = $state<'earlier' | 'other' | null>(null);
  let retry = $state<(() => void) | null>(null);
  let indexFailed = $state(false);
  let stopped = $state<'changed' | 'unavailable' | null>(null);
  let view: ThreadView;

  function failed(error: unknown, again: () => void, index = false) {
    if (error instanceof ApiError && [401, 404, 409].includes(error.status)) {
      stopped = error.status === 409 ? 'changed' : 'unavailable';
      reader.abort();
    } else if (index) indexFailed = true;
    else retry = again;
  }

  async function loadIndex() {
    indexFailed = false;
    try {
      const prompts = await threadsApi.prompts(resource, first.revision, lifetime.signal);
      if (!lifetime.signal.aborted) navigation = prompts.map(({position, preview}, index) => ({id: `turn-${position}`, index, preview}));
    } catch (error) { if (!lifetime.signal.aborted) failed(error, loadIndex, true); }
  }

  async function extend(up: boolean, initial = false) {
    if (busy || stopped || (up ? before : after) === null) return;
    const {signal} = reader;
    busy = up ? 'earlier' : 'other';
    retry = null;
    try {
      const target = (initial || up ? 0 : await view.contentHeight(0)) + 2 * window.innerHeight;
      for (let loaded = 1; loaded <= (initial ? 2 : 1); loaded++) {
        if (initial && await view.contentHeight(target) >= target) break;
        const cursor = up ? before : after;
        if (cursor === null || signal.aborted) break;
        const page = await threadsApi.window(resource, up ? {before: cursor} : {after: cursor}, first.revision, signal);
        if (signal.aborted) break;
        if (up) {
          const restore = view.preserveViewport();
          entries = [...page.entries, ...entries];
          before = page.prev_before;
          await restore();
        } else {
          entries = [...entries, ...page.entries];
          after = page.next_after;
        }
      }
      if (!up && !signal.aborted) await view.contentHeight(target);
    } catch (error) { if (!signal.aborted) failed(error, () => extend(up)); }
    finally { if (!signal.aborted) busy = null; }
  }

  async function navigate(id?: string) {
    if (stopped || (id === undefined && pendingEnd)) return;
    pendingEnd = id === undefined;
    scrollIntent = 0;
    reader.abort();
    reader = new AbortController();
    const {signal} = reader;
    const position = id === undefined ? undefined : Number(id.slice(5));
    const replacing = position === undefined ? after !== null : !entries.some((entry) => entry.position === position);
    busy = 'other';
    retry = null;
    try {
      if (replacing) {
        const page = await threadsApi.window(resource, position === undefined ? {before: 'end'} : {from: position}, first.revision, signal);
        if (signal.aborted) return;
        entries = page.entries;
        before = page.prev_before;
        after = page.next_after;
        view.resetWindow(position ?? Infinity);
        if (id !== undefined) await view.contentHeight(2 * window.innerHeight);
      }
      if (signal.aborted) return;
      if (id === undefined) await view.revealEnd(signal);
      else await view.reveal(id, signal);
    } catch (error) {
      if (!signal.aborted) failed(error, () => navigate(id));
      return;
    } finally { if (!signal.aborted) { busy = null; pendingEnd = false; } }
    if (!signal.aborted && replacing && before !== null && view.nearEdge(true, 1)) void extend(true);
  }

  async function expand(position: number) {
    if (busy || stopped) return;
    const {signal} = reader;
    busy = 'other';
    retry = null;
    try {
      const message = await threadsApi.message(resource, position, first.revision, signal);
      if (!signal.aborted) entries = entries.map((entry) => entry.position === position ? {position, message, expanded: true} : entry);
    } catch (error) { if (!signal.aborted) failed(error, () => expand(position)); }
    finally { if (!signal.aborted) busy = null; }
  }

  function approach(delta: number) {
    const up = delta < 0;
    if (delta && (up ? before : after) !== null && !retry && !busy && !stopped && view.nearEdge(up)) void extend(up);
  }

  function nestedScroll(target: EventTarget | null, delta: number) {
    if (!(target instanceof Element)) return false;
    if (target.closest('.prompt-nav, input, textarea, select, [contenteditable="true"]')) return true;
    for (let node: Element | null = target; node && node !== document.body; node = node.parentElement) {
      if (node.scrollHeight > node.clientHeight && /auto|scroll/.test(getComputedStyle(node).overflowY) &&
        (delta < 0 ? node.scrollTop > 0 : node.scrollTop + node.clientHeight < node.scrollHeight - 1)) return true;
    }
    return false;
  }

  let touchY = 0;
  let scrollIntent = 0;
  let lastY = 0;
  let dragging = false;
  function intent(delta: number, target: EventTarget | null) {
    if (nestedScroll(target, delta)) { scrollIntent = 0; return; }
    scrollIntent = Math.sign(delta);
    approach(delta);
  }
  function scrolled() {
    const delta = window.scrollY - lastY;
    lastY = window.scrollY;
    if (dragging || Math.sign(delta) === scrollIntent) approach(delta);
  }
  function key(event: KeyboardEvent) {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
    if (event.key === ' ' && event.target instanceof Element && event.target.closest('button, a, summary, [role="button"]')) return;
    const down = ['ArrowDown', 'PageDown', 'End'].includes(event.key) || (event.key === ' ' && !event.shiftKey);
    const up = ['ArrowUp', 'PageUp', 'Home'].includes(event.key) || (event.key === ' ' && event.shiftKey);
    if (up || down) intent(up ? -1 : 1, event.target);
  }
  onMount(() => {
    lastY = window.scrollY;
    void loadIndex();
    void extend(false, true);
    return () => { lifetime.abort(); reader.abort(); };
  });
</script>

<svelte:window onwheel={(event) => intent(event.deltaY, event.target)} onkeydown={key} onscroll={scrolled}
  onscrollend={() => scrollIntent = 0}
  onpointerdown={(event) => { dragging = event.clientX >= document.documentElement.clientWidth - 16; }} onpointerup={() => dragging = false}
  ontouchstart={(event) => { touchY = event.touches[0].clientY; }}
  ontouchmove={(event) => { const next = event.touches[0].clientY; intent(touchY - next, event.target); touchY = next; }} />

<ThreadView bind:this={view} {thread} {entries} {navigation} onnavigate={navigate} onend={() => navigate()} pendingEnd={pendingEnd && !stopped} hasMore={after !== null && !stopped && !retry} hasEarlier={before !== null} loadingEarlier={busy === 'earlier' && !stopped} {editableTitle} {ontitlechange} {titleAction}>
  {#snippet expansion(position: number, size: number, compressed: boolean)}
    <button class="reader-action" disabled={!!busy || !!stopped} onclick={() => expand(position)}>
      {$t('detail.expandMessage')} ({(size / 1048576).toFixed(2)} MiB{compressed ? ' · zstd' : ''})
    </button>
  {/snippet}
</ThreadView>
{#if stopped || retry || indexFailed}
  <div class="reader-status" role="alert">
    {#if stopped}
      {$t(stopped === 'changed' ? 'detail.threadChanged' : 'shared.notFound')}
      <button onclick={() => location.reload()}>{$t('detail.reload')}</button>
    {:else}
      {$t('common.error')}
      <button onclick={() => retry ? retry() : loadIndex()}>{$t('common.retry')}</button>
    {/if}
  </div>
{/if}

<style>
  .reader-action { margin: var(--space-3) 0; padding: var(--space-2) var(--space-4); cursor: pointer; }
  .reader-status { position: fixed; bottom: 1rem; left: 50%; transform: translateX(-50%); z-index: 35; padding: .5rem; background: var(--color-bg-elevated); }
</style>
