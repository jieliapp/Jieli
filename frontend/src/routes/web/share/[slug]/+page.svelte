<script lang="ts">
  import { page } from '$app/stores';
  import { t } from '$lib/stores/locale';
  import { threadsApi } from '$lib/api/threads';
  import type { TranscriptPage } from '$lib/api/types';
  import PagedThreadView from '$lib/components/thread/PagedThreadView.svelte';
  import Badge from '$lib/components/ui/Badge.svelte';
  import Spinner from '$lib/components/ui/Spinner.svelte';

  let first = $state.raw<TranscriptPage>();
  const resource = $derived(`/share/${encodeURIComponent($page.params.slug ?? '')}`);
  let loading = $state(true);
  // Single ambiguous failure state — must not leak whether a private thread exists.
  let failed = $state(false);

  $effect(() => {
    const controller = new AbortController();
    loading = true;
    failed = false;
    threadsApi.page(resource, undefined, undefined, controller.signal)
      .then((result) => { if (!controller.signal.aborted) first = result; })
      .catch(() => { if (!controller.signal.aborted) failed = true; })
      .finally(() => { if (!controller.signal.aborted) loading = false; });
    return () => controller.abort();
  });
</script>

<div class="app-container">
  {#if loading}
    <div class="state"><Spinner /></div>
  {:else if failed || !first?.thread}
    <div class="state"><p class="muted">{$t('shared.notFound')}</p></div>
  {:else}
    <div class="shared-head">
      <Badge tone="neutral">{$t('shared.readOnly')}</Badge>
    </div>
    {#key $page.url.search}
      <PagedThreadView thread={first.thread} {first} {resource} targetTurn={$page.url.searchParams.get('turn') ?? ''} />
    {/key}
  {/if}
</div>

<style>
  .shared-head {
    margin-bottom: var(--space-5);
  }

  .state {
    display: flex;
    justify-content: center;
    padding: var(--space-10) 0;
  }

  .muted {
    color: var(--color-text-muted);
  }
</style>
