<script lang="ts">
  let { title = undefined }: { title?: string } = $props();
</script>

<svg viewBox="0 0 20 20" role={title ? 'img' : undefined} aria-hidden={title ? undefined : 'true'}>
  {#if title}
    <title>{title}</title>
  {/if}
  <path d="M5.5 3.25h6.75L15.75 6.75v9a1.5 1.5 0 0 1-1.5 1.5H5.5a1.5 1.5 0 0 1-1.5-1.5v-11a1.5 1.5 0 0 1 1.5-1.5Z" />
  <path d="M12 3.5v3.5h3.5" />
  <path d="M7.25 10.25h5.5M7.25 13.25h4" opacity=".7" />
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
