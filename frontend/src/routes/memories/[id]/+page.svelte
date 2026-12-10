<script lang="ts">
  import { page } from '$app/stores';
  import { t } from '$lib/stores/locale';
  import { session } from '$lib/stores/session';
  import { memoriesApi } from '$lib/api/memories';
  import { ApiError } from '$lib/api/client';
  import { providerMeta } from '$lib/providers/registry';
  import { timeAgo } from '$lib/utils';
  import { stripDuplicateLeadingHeading, stripYamlFrontmatter } from '$lib/components/thread/markdown';
  import type { MemoryDetail } from '$lib/api/types';
  import MarkdownView from '$lib/components/thread/MarkdownView.svelte';
  import MemorySidebar from '$lib/components/memory/MemorySidebar.svelte';
  import ErrorState from '$lib/components/layout/ErrorState.svelte';
  import Spinner from '$lib/components/ui/Spinner.svelte';
  import Button from '$lib/components/ui/Button.svelte';

  let memory = $state<MemoryDetail | null>(null);
  let loading = $state(true);
  let status = $state<'ok' | 'notfound' | 'unauthorized' | 'error'>('ok');
  let controller: AbortController | undefined;
  let requestID = 0;

  const currentID = $derived($page.params.id ?? '');
  const displayTitle = $derived(memory ? memory.title || memory.relative_path : '');
  const providerLabel = $derived(
    memory ? (providerMeta(memory.provider)?.label ?? memory.provider) : ''
  );
  const ownerName = $derived($session.user?.display_name || $session.user?.username || '');
  const ownerProfileUrl = $derived($session.user?.username ? `/@${encodeURIComponent($session.user.username)}` : '');
  const displayContent = $derived.by(() => {
    if (!memory) return '';
    const withoutFrontmatter = stripYamlFrontmatter(memory.content);
    return stripDuplicateLeadingHeading(withoutFrontmatter, displayTitle);
  });

  async function load(id: string) {
    if (id.endsWith('.md') || id.endsWith('.json')) {
      location.href = `/memories/${id}`;
      return;
    }
    controller?.abort();
    controller = new AbortController();
    const reqId = ++requestID;
    loading = true;
    status = 'ok';
    try {
      const next = await memoriesApi.detail(id, undefined, controller.signal);
      if (reqId !== requestID) return;
      memory = next;
    } catch (err) {
      if (reqId !== requestID) return;
      if ((err as Error).name === 'AbortError') return;
      memory = null;
      if (err instanceof ApiError && err.status === 404) status = 'notfound';
      else if (err instanceof ApiError && err.status === 401) status = 'unauthorized';
      else status = 'error';
    } finally {
      if (reqId === requestID) loading = false;
    }
  }

  $effect(() => {
    const id = currentID;
    if (id) load(id);
    return () => {
      controller?.abort();
    };
  });
</script>

<svelte:head>
  {#if memory}<title>{displayTitle} · {$t('memories.title')} · Jieli</title>{/if}
</svelte:head>

<div class="app-container detail-container">
  {#if loading}
    <div class="state"><Spinner /></div>
  {:else if status === 'notfound'}
    <ErrorState />
  {:else if status === 'unauthorized'}
    <div class="state">
      <p class="muted">{$t('memories.privateOnly')}</p>
      <Button href="/web/auth/signin" variant="primary">{$t('nav.signIn')}</Button>
    </div>
  {:else if status === 'error'}
    <div class="state">
      <p class="muted">{$t('common.error')}</p>
      <Button variant="secondary" onclick={() => load(currentID)}>{$t('common.retry')}</Button>
    </div>
  {:else if memory}
    <div class="detail-grid">
      <div class="memory-view">
        <article class="memory-article">
          <header class="memory-head">
            <div class="title-row">
              <h1>{displayTitle}</h1>
              <div class="title-action-slot">
                <MemorySidebar {memory} mobile />
              </div>
            </div>
            <div class="memory-meta">
              <div class="byline">
                {#if ownerProfileUrl}
                  <a class="owner-link" href={ownerProfileUrl} aria-label={`View @${$session.user?.username} profile`}>
                    {#if $session.user?.avatar_url}
                      <img class="avatar" src={$session.user.avatar_url} alt="" loading="lazy" />
                    {/if}
                    {#if ownerName}<span class="owner">{ownerName}</span>{/if}
                    {#if ownerName && $session.user?.username}<span class="dot">·</span>{/if}
                    <span class="handle">@{$session.user?.username}</span>
                  </a>
                {:else if providerLabel}
                  <span class="owner">{providerLabel}</span>
                {/if}
                <span class="time" title={memory.content_updated_at}>{timeAgo(memory.content_updated_at)}</span>
              </div>
            </div>
          </header>

          <div class="memory-body">
            <MarkdownView source={displayContent} strictLinks />
          </div>
        </article>
      </div>

      <MemorySidebar {memory} />
    </div>
  {/if}
</div>

<style>
  .detail-grid {
    position: relative;
    display: flex;
    justify-content: center;
    align-items: flex-start;
  }

  .detail-container {
    width: 100%;
    max-width: none;
    margin-top: -0.5rem;
    padding-left: var(--space-6);
    padding-right: var(--space-6);
  }

  .memory-view {
    display: flex;
    justify-content: center;
    gap: var(--space-4);
    min-width: 0;
    width: min(880px, calc(100vw - 580px));
    font-size: 0.86rem;
  }

  .memory-article {
    flex: 1;
    min-width: 0;
    max-width: 840px;
    margin: 0 auto;
    padding-bottom: var(--space-10);
  }

  .title-row {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-2);
    min-width: 0;
    position: relative;
  }

  .title-action-slot {
    display: none;
    flex: 0 0 auto;
    align-self: flex-start;
    margin-top: -0.2rem;
  }

  .memory-head h1 {
    font-size: clamp(1.25rem, 1.55vw, 1.55rem);
    flex: 1;
    min-width: 0;
    margin: 0 0 var(--space-3);
    text-align: center;
    font-weight: 650;
    line-height: 1.24;
    max-width: 100%;
    text-wrap: balance;
    word-break: break-word;
  }

  .memory-meta {
    display: flex;
    flex-direction: column;
    align-items: center;
    width: 100%;
    max-width: 100%;
    margin: 0 auto var(--space-6);
    gap: 0.45rem;
  }

  .byline {
    display: flex;
    justify-content: center;
    flex-wrap: wrap;
    gap: 0.4rem;
    align-items: center;
    color: var(--color-text-muted);
    font-size: 0.82rem;
    line-height: 1.2;
    text-align: center;
  }

  .owner-link {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    color: inherit;
    text-decoration: none;
  }

  .owner-link:hover .owner,
  .owner-link:hover .handle {
    color: var(--color-text);
  }

  .avatar {
    width: 1.45rem;
    height: 1.45rem;
    border-radius: var(--radius-full);
    object-fit: cover;
    border: 1px solid var(--color-border);
  }

  .owner {
    color: var(--color-text);
    font-weight: 600;
  }

  .dot {
    color: var(--color-text-subtle);
  }

  .handle {
    font-family: inherit;
  }

  .memory-body {
    min-width: 0;
    max-width: 100%;
    margin: 0 auto;
    font-size: 0.85rem;
    line-height: 1.52;
  }

  .detail-grid :global(.sidebar) {
    position: absolute;
    top: 0;
    right: var(--space-2);
  }

  @media (max-width: 1480px) {
    .detail-grid :global(.sidebar) {
      right: calc(var(--space-2) - var(--space-6));
    }
  }

  @media (max-width: 1180px) {
    .detail-grid {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: var(--space-6);
    }

    .detail-container {
      padding-left: var(--space-3);
      padding-right: var(--space-3);
    }

    .memory-view {
      grid-column: 1;
      width: 100%;
    }

    .title-row {
      display: grid;
      grid-template-columns: 2rem minmax(0, 1fr) 2rem;
      gap: var(--space-2);
    }

    .memory-head h1 {
      grid-column: 2;
    }

    .title-action-slot {
      display: block;
      grid-column: 3;
    }

    .detail-grid :global(.sidebar) {
      display: none;
    }
  }

  @media (max-width: 880px) {
    .memory-view {
      font-size: 0.95rem;
    }

    .memory-head h1 {
      font-size: 1.32rem;
    }

    .memory-body {
      font-size: 0.95rem;
      line-height: 1.56;
    }

    .byline {
      font-size: 0.85rem;
    }
  }

  .state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-10) 0;
  }

  .muted {
    color: var(--color-text-muted);
  }
</style>
