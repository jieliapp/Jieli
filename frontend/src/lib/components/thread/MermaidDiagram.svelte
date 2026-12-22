<script lang="ts">
  import { renderMermaidSVG, THEMES } from 'beautiful-mermaid';
  import { t } from '$lib/stores/locale';
  import type { CodeTheme } from './markdown';

  let { body, theme }: { body: HTMLElement; theme: CodeTheme } = $props();
  let showSource = $state(false);
  let dialog = $state<HTMLDialogElement>();
  let expanded = $state(false);
  let image = $state('');

  function expand() {
    expanded = true;
    dialog?.showModal();
  }

  $effect(() => {
    try {
      const svg = renderMermaidSVG(body.textContent ?? '', {
        ...THEMES[`zinc-${theme}`],
        bg: theme === 'dark' ? '#24292e' : '#f7f6f3',
        padding: 12,
        nodeSpacing: 16,
        layerSpacing: 28
      });
      if (svg.includes('viewBox="0 0 0 0"')) return;
      // Keep renderer CSS isolated in an image, using only local fonts.
      const local = svg.replace(/@import url\([^\n]+/, '')
        .replace('</style>', '.node[data-shape="rectangle"] rect { rx: 5px; ry: 5px; }</style>');
      image = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(local);
    } catch {
      // Unsupported Mermaid syntax stays in the original code block.
    }
  });

  $effect(() => {
    body.hidden = !!image && !showSource;
    return () => { body.hidden = false; };
  });
</script>

{#if image}
  <div class="controls">
    <button type="button" onclick={() => showSource = !showSource}>
      {$t(showSource ? 'mermaid.diagram' : 'mermaid.source')}
    </button>
    {#if !showSource}
      <button type="button" onclick={expand}>{$t('mermaid.expand')}</button>
    {/if}
  </div>
  {#if !showSource}
    <div class="preview">
      <img src={image} alt="Mermaid {$t('mermaid.diagram')}" onerror={() => image = ''} />
    </div>
    <dialog bind:this={dialog} onclose={() => expanded = false} aria-label={$t('mermaid.diagram')}>
      <form method="dialog"><button>{$t('common.close')}</button></form>
      {#if expanded}
        <div class="canvas"><img src={image} alt="Mermaid {$t('mermaid.diagram')}" /></div>
      {/if}
    </dialog>
  {/if}
{/if}

<style>
  .controls {
    position: absolute;
    top: 0.3rem;
    right: calc(1rem + 26px);
    display: flex;
    gap: var(--space-1);
  }
  button {
    height: 26px;
    padding: 0 var(--space-2);
    border: 0;
    border-radius: var(--radius-sm);
    color: var(--color-text-muted);
    background: transparent;
    font-size: 0.8rem;
    cursor: pointer;
  }
  button:hover { background: var(--color-bg-hover); }
  .preview, dialog { background: #f7f6f3; }
  :global(.code-theme-dark) :is(.preview, dialog) { background: #24292e; }
  :global(.code-theme-dark) button { color: #c9d1d9; }
  :global(.code-theme-dark) button:hover { background: #30363d; }
  .preview, .canvas { overflow: auto; }
  .preview > img, .canvas > img {
    display: block;
    max-width: none;
    margin: auto;
  }
  dialog {
    width: 100vw;
    height: 100dvh;
    max-width: none;
    max-height: none;
    padding: 0;
    border: none;
  }
  dialog[open] { display: flex; flex-direction: column; }
  form { text-align: right; padding: var(--space-2); }
  .canvas { display: flex; flex: 1; }
  .canvas img { flex: none; zoom: 1.5; }
</style>
