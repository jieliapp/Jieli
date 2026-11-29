<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte';
  import type { ThreadDetail, TranscriptEntry, TranscriptPage } from '$lib/api/types';
  import { ApiError } from '$lib/api/client';
  import { threadsApi } from '$lib/api/threads';
  import { t } from '$lib/stores/locale';
  import ThreadView from './ThreadView.svelte';

  let { thread, first, resource, editableTitle, ontitlechange, titleAction }: {
    thread: ThreadDetail; first: TranscriptPage; resource: string; editableTitle?: boolean;
    ontitlechange?: (title: string) => Promise<void>; titleAction?: Snippet;
  } = $props();
  let entries = $state.raw<TranscriptEntry[]>(untrack(() => first.entries));
  let after = $state(untrack(() => first.next_after));
  let busy = $state(false);
  let expanding = $state<number | null>(null);
  let failure = $state<'page' | number | 'changed' | 'unavailable' | null>(null);
  let view: ThreadView;
  const controller = new AbortController();

  function failed(error: unknown, operation: 'page' | number) {
    if (controller.signal.aborted) return;
    failure = error instanceof ApiError && error.status === 409 ? 'changed'
      : error instanceof ApiError && [401, 404].includes(error.status) ? 'unavailable' : operation;
  }

  async function fill(initial = false) {
    if (busy || (!initial && after === null)) return;
    busy = true;
    failure = null;
    try {
      const target = (initial ? 0 : await view.contentHeight(0)) + 2 * window.innerHeight;
      for (let pages = initial ? 1 : 0; pages < 3 && after !== null; pages++) {
        if (controller.signal.aborted || await view.contentHeight(target) >= target) break;
        const page = await threadsApi.page(resource, after, first.revision, controller.signal);
        if (controller.signal.aborted) break;
        entries = [...entries, ...page.entries];
        after = page.next_after;
      }
      if (!controller.signal.aborted) await view.contentHeight(target);
    } catch (error) { failed(error, 'page'); }
    finally { busy = false; }
  }

  async function expand(position: number) {
    if (busy || expanding !== null) return;
    expanding = position;
    failure = null;
    try {
      const message = await threadsApi.message(resource, position, first.revision, controller.signal);
      entries = entries.map((entry) => entry.position === position ? { position, message, expanded: true } : entry);
    } catch (error) { failed(error, position); }
    finally { expanding = null; }
  }

  onMount(() => {
    void fill(true);
    return () => controller.abort();
  });
</script>

<ThreadView bind:this={view} {thread} {entries} {editableTitle} {ontitlechange} {titleAction}>
  {#snippet expansion(position: number, size: number, compressed: boolean)}
    <button class="reader-action" disabled={busy || expanding !== null || failure === 'changed' || failure === 'unavailable'} onclick={() => expand(position)}>
      {failure === position ? $t('common.retry') : $t('detail.expandMessage')} ({(size / 1048576).toFixed(2)} MiB{compressed ? ' · zstd' : ''})
    </button>
    {#if failure === position}<span role="alert">{$t('common.error')}</span>{/if}
  {/snippet}
  {#snippet footer()}
    {#if failure === 'changed' || failure === 'unavailable'}
      <p role="status">{$t(failure === 'changed' ? 'detail.threadChanged' : 'shared.notFound')}</p>
      <button class="reader-action" onclick={() => location.reload()}>{$t('detail.reload')}</button>
    {:else if after !== null}
      {#if failure === 'page'}<span role="alert">{$t('common.error')}</span>{/if}
      <button class="reader-action" disabled={busy || expanding !== null} onclick={() => fill()}>
        {$t(busy ? 'common.loading' : failure === 'page' ? 'common.retry' : 'detail.loadMore')}
      </button>
    {/if}
  {/snippet}
</ThreadView>

<style>
  .reader-action { margin: var(--space-3) 0; padding: var(--space-2) var(--space-4); cursor: pointer; }
</style>
