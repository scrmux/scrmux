<script lang="ts">
  import Modal from './Modal.svelte';
  import { releaseStore } from '../stores/release.svelte';
  import { i18n } from '../stores/i18n.svelte';
  import {
    formatReleaseDate,
    parseReleaseBody,
    type InlineToken,
  } from '../utils/release-markdown';

  const isUpdate = $derived(releaseStore.mode === 'update-available');
  const versionLabel = $derived(
    releaseStore.release?.tag_name || releaseStore.release?.name || ''
  );
  const modalTitle = $derived(
    isUpdate
      ? `${i18n.t('release.update_title_prefix')} ${versionLabel}`
      : `${i18n.t('release.updated_title_prefix')} ${versionLabel}`
  );
  const subtitle = $derived.by(() => {
    if (isUpdate) {
      return `${releaseStore.currentVersion} → ${versionLabel}`;
    }
    const date = formatReleaseDate(releaseStore.release?.published_at || '');
    return date ? `${i18n.t('release.published_prefix')}: ${date}` : '';
  });
  const releaseUrl = $derived(
    releaseStore.release?.html_url || `${releaseStore.repoUrl}/releases`
  );
  const blocks = $derived(parseReleaseBody(releaseStore.release?.body || ''));
</script>

{#snippet renderInline(tokens: InlineToken[])}
  {#each tokens as token, idx (idx)}
    {#if token.type === 'code'}
      <code>{token.text}</code>
    {:else if token.type === 'bold'}
      <strong>{token.text}</strong>
    {:else if token.type === 'link'}
      <a href={token.href} target="_blank" rel="noopener noreferrer">{token.text}</a>
    {:else}
      {token.text}
    {/if}
  {/each}
{/snippet}

<Modal
  open={releaseStore.open && Boolean(releaseStore.release)}
  title={modalTitle}
  onClose={() => releaseStore.close()}
>
  <div class="rel-content">
    <div class="rel-meta">
      <span class={['rel-badge', { updated: !isUpdate }]}>
        {isUpdate ? i18n.t('release.update_badge') : i18n.t('release.updated_badge')}
      </span>
      {#if subtitle}
        <span class="rel-subtitle mono">{subtitle}</span>
      {/if}
    </div>

    <div class="rel-body">
      {#if blocks.length === 0}
        <p class="rel-empty">{i18n.t('release.no_notes')}</p>
      {:else}
        {#each blocks as block, bi (bi)}
          {#if block.type === 'heading'}
            {#if block.level === 3}
              <h3>{@render renderInline(block.tokens)}</h3>
            {:else}
              <h4>{@render renderInline(block.tokens)}</h4>
            {/if}
          {:else if block.type === 'list'}
            <ul>
              {#each block.items as item, ii (ii)}
                <li>{@render renderInline(item)}</li>
              {/each}
            </ul>
          {:else}
            <p>{@render renderInline(block.tokens)}</p>
          {/if}
        {/each}
      {/if}
    </div>
  </div>

  {#snippet footer()}
    {#if isUpdate}
      <button
        type="button"
        class="btn-ghost"
        onclick={() => releaseStore.ignoreActiveUpdate()}
      >
        {i18n.t('release.btn_ignore')}
      </button>
      <button type="button" class="btn-secondary" onclick={() => releaseStore.close()}>
        {i18n.t('release.btn_later')}
      </button>
      <a
        class="btn-primary"
        href={releaseUrl}
        target="_blank"
        rel="noopener noreferrer"
        onclick={() => releaseStore.close()}
      >
        {i18n.t('release.btn_view_release')}
      </a>
    {:else}
      <a
        class="btn-secondary"
        href={releaseUrl}
        target="_blank"
        rel="noopener noreferrer"
        onclick={() => releaseStore.close()}
      >
        {i18n.t('release.btn_view_release')}
      </a>
      <button type="button" class="btn-primary" onclick={() => releaseStore.close()}>
        {i18n.t('release.btn_got_it')}
      </button>
    {/if}
  {/snippet}
</Modal>

<style>
  .rel-content {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .rel-meta {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .rel-badge {
    font-size: 11px;
    font-weight: 600;
    padding: 2px 9px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);

    &.updated {
      background: var(--success-soft);
      color: var(--success);
    }
  }

  .rel-subtitle {
    font-size: 12px;
    color: var(--text-secondary);
  }

  .mono {
    font-family: ui-monospace, SFMono-Regular, monospace;
  }

  .rel-body {
    max-height: 52vh;
    overflow-y: auto;
    padding: 12px 14px;
    border-radius: 10px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    font-size: 13px;
    line-height: 1.6;
    color: var(--text-secondary);

    h3 {
      margin: 12px 0 6px;
      font-size: 14px;
      font-weight: 600;
      color: var(--text-primary);
      &:first-child { margin-top: 0; }
    }

    h4 {
      margin: 10px 0 4px;
      font-size: 13px;
      font-weight: 600;
      color: var(--text-primary);
    }

    p {
      margin: 6px 0;
      &:first-child { margin-top: 0; }
      &:last-child { margin-bottom: 0; }
    }

    ul {
      margin: 6px 0;
      padding-left: 18px;
    }

    li {
      margin: 3px 0;
    }

    code {
      font-family: ui-monospace, SFMono-Regular, monospace;
      font-size: 12px;
      padding: 1px 5px;
      border-radius: 5px;
      background: var(--bg-hover);
      color: var(--text-primary);
    }

    a {
      color: var(--accent);
      text-decoration: none;
      word-break: break-all;
      &:hover { text-decoration: underline; }
    }
  }

  .rel-empty {
    color: var(--text-muted);
    font-style: italic;
  }

  .btn-primary,
  .btn-secondary,
  .btn-ghost {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    text-decoration: none;
    cursor: pointer;
  }

  .btn-primary {
    background: var(--accent);
    color: var(--accent-fg);
  }

  .btn-secondary {
    background: var(--bg-canvas);
    border: 1px solid var(--border-strong);
    color: var(--text-primary);
  }

  .btn-ghost {
    margin-right: auto;
    color: var(--text-muted);
    &:hover {
      color: var(--text-primary);
      background: var(--bg-hover);
    }
  }
</style>