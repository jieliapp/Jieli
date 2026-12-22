<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte';
  import type { ThreadDetail, TranscriptEntry, TranscriptPage } from '$lib/api/types';
  import { ApiError } from '$lib/api/client';
  import { threadsApi } from '$lib/api/threads';
  import { t } from '$lib/stores/locale';
  import ThreadView from './ThreadView.svelte';
  import { session } from '$lib/stores/session';
  import { messageMarkdown, type UserAnchor } from './normalize';

  let { thread, first, resource, editableTitle, ontitlechange, titleAction, targetTurn = '', targetTool = '' }: {
    thread: ThreadDetail; first: TranscriptPage; resource: string; editableTitle?: boolean;
    ontitlechange?: (title: string) => Promise<void>; titleAction?: Snippet;
    targetTurn?: string; targetTool?: string;
  } = $props();
  let entries = $state.raw<TranscriptEntry[]>(untrack(() => first.entries));
  let before = $state(untrack(() => first.prev_before));
  let after = $state(untrack(() => first.next_after));
  let navigation = $state.raw<UserAnchor[]>([]);
  const lifetime = new AbortController();
  const hasTarget = $derived(/^turn-\d+(-content-\d+)?$/.test(targetTurn));
  const fullTarget = $derived(targetTool && (first.next_after !== null || first.entries.some(entry => !entry.message)) ? resource : '');
  const targetDetail = $derived(fullTarget ? threadsApi.detail(fullTarget.slice('/threads/'.length), lifetime.signal) : null);
  const canBookmark = $derived(resource.startsWith('/threads/') && !!$session.user);
  let saving = $state(false);
  let failedBookmark = $state<UserAnchor>();

  async function setBookmark(anchor: UserAnchor) {
    if (saving || stopped || !canBookmark) return;
    saving = true;
    failedBookmark = undefined;
    try {
      const position = Number(anchor.id.slice(5));
      const bookmarked = await threadsApi.bookmark(resource, first.revision, position, !anchor.bookmarked);
      navigation = navigation.map(item => item.id === anchor.id ? { ...item, bookmarked } : item);
    } catch (error) {
      if (lifetime.signal.aborted) return;
      if (error instanceof ApiError && error.status === 409) failed(error, () => setBookmark(anchor));
      else failedBookmark = anchor;
    } finally {
      saving = false;
    }
  }

  async function readQuestion(anchor: UserAnchor) {
    const position = Number(anchor.id.slice(5));
    const loaded = entries.find(item => item.position === position)?.message;
    const message = loaded ?? await threadsApi.message(resource, position, first.revision, lifetime.signal);
    return messageMarkdown(message);
  }

  let reader = new AbortController();
  let pendingEnd = $state(false);
  let busy = $state<'earlier' | 'other' | null>(null);
  let retry = $state<(() => void) | null>(null);
  let indexFailed = $state(false);
  let stopped = $state<'changed' | 'unavailable' | null>(null);
  let view = $state<ThreadView>();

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
      if (!lifetime.signal.aborted) navigation = prompts.map(({position, preview, bookmarked}, index) => ({id: `turn-${position}`, index, preview, bookmarked}));
    } catch (error) { if (!lifetime.signal.aborted) failed(error, loadIndex, true); }
  }

  async function extend(up: boolean, initial = false) {
    const currentView = view;
    if (!currentView || busy || stopped || (up ? before : after) === null) return;
    const {signal} = reader;
    busy = up ? 'earlier' : 'other';
    retry = null;
    try {
      const target = (initial || up ? 0 : await currentView.contentHeight(0)) + 2 * window.innerHeight;
      for (let loaded = 1; loaded <= (initial ? 2 : 1); loaded++) {
        if (initial && await currentView.contentHeight(target) >= target) break;
        const cursor = up ? before : after;
        if (cursor === null || signal.aborted) break;
        const page = await threadsApi.window(resource, up ? {before: cursor} : {after: cursor}, first.revision, signal);
        if (signal.aborted) break;
        if (up) {
          const restore = currentView.preserveViewport();
          entries = [...page.entries, ...entries];
          before = page.prev_before;
          await restore();
        } else {
          entries = [...entries, ...page.entries];
          after = page.next_after;
        }
      }
      if (!up && !signal.aborted) await currentView.contentHeight(target);
    } catch (error) { if (!signal.aborted) failed(error, () => extend(up)); }
    finally { if (!signal.aborted) busy = null; }
  }

  async function navigate(id?: string) {
    const currentView = view;
    if (!currentView || stopped || (id === undefined && pendingEnd)) return;
    pendingEnd = id === undefined;
    scrollIntent = 0;
    reader.abort();
    reader = new AbortController();
    const {signal} = reader;
    const position = id === undefined ? undefined : Number(id.split('-')[1]);
    const replacing = position === undefined ? after !== null : !entries.some((entry) => entry.position === position);
    busy = 'other';
    retry = null;
    try {
      if (replacing) {
        const page = await threadsApi.window(resource, position === undefined ? {before: 'end'} : {from: position}, first.revision, signal);
        if (signal.aborted) return;
        if (!page.entries.length) return;
        entries = page.entries;
        before = page.prev_before;
        after = page.next_after;
        currentView.resetWindow(position ?? Infinity);
        if (id !== undefined) await currentView.contentHeight(2 * window.innerHeight);
      }
      if (signal.aborted) return;
      if (id === undefined) await currentView.revealEnd(signal);
      else await currentView.reveal(id, signal);
    } catch (error) {
      if (!signal.aborted) failed(error, () => navigate(id));
      return;
    } finally { if (!signal.aborted) { busy = null; pendingEnd = false; } }
    if (!signal.aborted && view === currentView && replacing && before !== null && currentView.nearEdge(true, 1)) void extend(true);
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
    if (!targetDetail && delta && (up ? before : after) !== null && !retry && !busy && !stopped && view?.nearEdge(up)) void extend(up);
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
    if (!targetDetail) {
      if (hasTarget && !targetTool) void navigate(targetTurn);
      else void extend(false, true);
    }
    return () => { lifetime.abort(); reader.abort(); };
  });
</script>

<svelte:window onwheel={(event) => intent(event.deltaY, event.target)} onkeydown={key} onscroll={scrolled}
  onscrollend={() => scrollIntent = 0}
  onpointerdown={(event) => { dragging = event.clientX >= document.documentElement.clientWidth - 16; }} onpointerup={() => dragging = false}
  ontouchstart={(event) => { touchY = event.touches[0].clientY; }}
  ontouchmove={(event) => { const next = event.touches[0].clientY; intent(touchY - next, event.target); touchY = next; }} />

{#if targetDetail}
  {#await targetDetail}
    <p role="status">{$t('common.loading')}</p>
  {:then detail}
    <ThreadView thread={{ ...thread, messages: detail.messages, message_positions: detail.message_positions }}
      {navigation} {readQuestion} onbookmark={canBookmark ? setBookmark : undefined} {saving} {targetTurn} {targetTool} {editableTitle} {ontitlechange} {titleAction} />
  {:catch}
    <button class="reader-action" onclick={() => location.reload()}>{$t('common.retry')}</button>
  {/await}
{:else}
<ThreadView bind:this={view} {thread} {entries} {navigation} {readQuestion} onbookmark={canBookmark ? setBookmark : undefined} {saving} onnavigate={navigate} onend={() => navigate()} pendingEnd={pendingEnd && !stopped} hasMore={after !== null && !stopped && !retry} hasEarlier={before !== null} loadingEarlier={busy === 'earlier' && !stopped} {targetTurn} {targetTool} {editableTitle} {ontitlechange} {titleAction}>
  {#snippet expansion(position: number, size: number, compressed: boolean)}
    <button class="reader-action" disabled={!!busy || !!stopped} onclick={() => expand(position)}>
      {$t('detail.expandMessage')} ({(size / 1048576).toFixed(2)} MiB{compressed ? ' · zstd' : ''})
    </button>
  {/snippet}
</ThreadView>
{/if}
{#if stopped || retry || indexFailed || failedBookmark}
  <div class="reader-status" role="alert">
    {#if stopped}
      {$t(stopped === 'changed' ? 'detail.threadChanged' : 'shared.notFound')}
      <button onclick={() => location.reload()}>{$t('detail.reload')}</button>
    {:else}
      {$t('common.error')}
      {#if failedBookmark}
        <button onclick={() => failedBookmark && setBookmark(failedBookmark)}>{$t('common.retry')}</button>
      {:else}
        <button onclick={() => retry ? retry() : loadIndex()}>{$t('common.retry')}</button>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .reader-action { margin: var(--space-3) 0; padding: var(--space-2) var(--space-4); cursor: pointer; }
  .reader-status { position: fixed; bottom: 1rem; left: 50%; transform: translateX(-50%); z-index: 35; padding: .5rem; background: var(--color-bg-elevated); }
</style>
