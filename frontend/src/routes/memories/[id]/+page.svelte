<script lang="ts">
  import { page } from '$app/stores';
  import { t } from '$lib/stores/locale';
  import { memoriesApi } from '$lib/api/memories';
  import { ApiError } from '$lib/api/client';
  import { providerMeta } from '$lib/providers/registry';
  import { copyToClipboard, timeAgo } from '$lib/utils';
  import { stripYamlFrontmatter } from '$lib/components/thread/markdown';
  import type { MemoryDetail } from '$lib/api/types';
  import MarkdownView from '$lib/components/thread/MarkdownView.svelte';
  import ErrorState from '$lib/components/layout/ErrorState.svelte';
  import Spinner from '$lib/components/ui/Spinner.svelte';
  import Button from '$lib/components/ui/Button.svelte';

  let memory = $state<MemoryDetail | null>(null);
  let loading = $state(true);
  let status = $state<'ok' | 'notfound' | 'unauthorized' | 'error'>('ok');
  let copied = $state(false);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  let controller: AbortController | undefined;
  let requestID = 0;

  const currentID = $derived($page.params.id ?? '');
  const provider = $derived(
    memory ? (providerMeta(memory.provider) ?? { id: memory.provider, label: memory.provider }) : null
  );
  const displayContent = $derived(memory ? stripYamlFrontmatter(memory.content) : '');

  function kindLabel(kind: MemoryDetail['kind']): string {
    if (kind === 'session_summary') return $t('memories.kindSessionSummary');
    if (kind === 'index') return $t('memories.kindIndex');
    return $t('memories.kindTopic');
  }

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

  async function copyLink() {
    if (!memory) return;
    const url = `${window.location.origin}/memories/${memory.public_id}`;
    const ok = await copyToClipboard(url);
    if (!ok) return;
    copied = true;
    clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copied = false;
    }, 1800);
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
  {#if memory}<title>{memory.title} · {$t('memories.title')} · Jieli</title>{/if}
</svelte:head>

<div class="app-container doc-container">
  <div class="breadcrumb">
    <a class="back-link" href="/memories">← {$t('memories.backToList')}</a>
  </div>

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
    <article class="doc-sheet">
      <header class="doc-header">
        <div class="doc-title-row">
          <h1 class="doc-title">{memory.title || memory.relative_path}</h1>
          <div class="doc-actions">
            <Button variant="secondary" onclick={copyLink}>
              {copied ? $t('memories.copiedLink') : $t('memories.copyLink')}
            </Button>
            {#if memory.origin_thread_url}
              <Button variant="secondary" href={memory.origin_thread_url}>
                {$t('memories.openOriginThread')}
              </Button>
            {/if}
          </div>
        </div>

        <div class="doc-meta">
          <span class={`kind-badge kind-${memory.kind}`}>{kindLabel(memory.kind)}</span>
          <span class="private-badge">{$t('memories.privateOnly')}</span>
          {#if provider}
            <span class="meta-item">{provider.label}</span>
          {/if}
          <span class="meta-item repo">{memory.repo}</span>
          <span class="meta-item path">{$t('memories.sourcePath')}: {memory.relative_path}</span>
          <span class="meta-item" title={memory.content_updated_at}>
            {$t('memories.updatedAt')} {timeAgo(memory.content_updated_at)}
          </span>
        </div>

        {#if memory.kind === 'session_summary'}
          <p class="summary-notice">{$t('memories.sessionSummaryNotice')}</p>
        {/if}
      </header>

      <div class="doc-body">
        <MarkdownView source={displayContent} strictLinks />
      </div>
    </article>
  {/if}
</div>

<style>
  .doc-container {
    max-width: 920px;
  }

  .breadcrumb {
    margin-bottom: var(--space-4);
  }

  .back-link {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    text-decoration: none;
  }

  .back-link:hover {
    color: var(--color-text);
  }

  .doc-sheet {
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-bg-elevated);
    overflow: hidden;
  }

  .doc-header {
    padding: var(--space-6);
    border-bottom: 1px solid var(--color-border);
    background: color-mix(in srgb, var(--color-bg-inset) 38%, transparent);
  }

  .doc-title-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-4);
    flex-wrap: wrap;
    margin-bottom: var(--space-3);
  }

  .doc-title {
    margin: 0;
    font-size: 1.4rem;
    font-weight: 700;
    line-height: 1.3;
    letter-spacing: -0.02em;
    min-width: 0;
    word-break: break-word;
  }

  .doc-actions {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  .doc-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-3);
    color: var(--color-text-muted);
    font-size: var(--text-xs);
  }

  .kind-badge,
  .private-badge {
    display: inline-flex;
    align-items: center;
    padding: 2px 9px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-full);
    background: var(--color-bg-inset);
    color: var(--color-text-muted);
    font-weight: 600;
  }

  .kind-session_summary {
    border-color: rgba(166, 124, 82, 0.35);
    background: rgba(166, 124, 82, 0.12);
    color: var(--color-warning);
  }

  .repo {
    font-weight: 600;
    color: var(--color-text);
  }

  .path {
    font-family: var(--font-code);
  }

  .summary-notice {
    margin: var(--space-3) 0 0;
    padding: var(--space-2) var(--space-3);
    border: 1px solid rgba(166, 124, 82, 0.3);
    border-radius: var(--radius-md);
    background: rgba(166, 124, 82, 0.08);
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    line-height: 1.5;
  }

  .doc-body {
    padding: var(--space-6);
    font-size: var(--text-base);
    line-height: 1.65;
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

  @media (max-width: 640px) {
    .doc-header,
    .doc-body {
      padding: var(--space-4);
    }
  }
</style>
