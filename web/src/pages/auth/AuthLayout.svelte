<script lang="ts">
  import type { Snippet } from 'svelte';
  import { app } from '../../lib/stores/app.svelte';
  import {i18n} from '../../lib/stores/i18n.svelte';

  let {
    title,
    subtitle,
    children,
  }: {
    title: string;
    subtitle: string;
    children: Snippet;
  } = $props();

  function toggleTheme() {
    app.setTheme(app.theme === 'light' ? 'dark' : 'light');
  }
</script>

<div class="auth-page">
  <button type="button" class="theme-btn" onclick={toggleTheme} title={i18n.t("common.toggle_theme")}>
    <span class="icon">{app.theme === 'light' ? 'dark_mode' : 'light_mode'}</span>
  </button>

  <main class="auth-card">
    <div class="header">
      <img src="/static/favicon/logo.svg" alt="Scrmux" class="logo" />
      <h1>{title}</h1>
      <p>{subtitle}</p>
    </div>

    {@render children()}
  </main>
</div>

<style>
  .auth-page {
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
    background: var(--bg-canvas);
    position: relative;
  }

  .theme-btn {
    position: fixed;
    top: 16px;
    right: 16px;
    width: 38px;
    height: 38px;
    border-radius: 10px;
    border: 1px solid var(--border);
    background: var(--bg-surface);
    color: var(--text-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;

    &:hover { border-color: var(--border-strong); color: var(--text-primary); }
  }

  .auth-card {
    width: 100%;
    max-width: 400px;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 18px;
    padding: 28px 26px;
    box-shadow: var(--shadow-lg);
  }

  .header {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    margin-bottom: 24px;

    h1 { margin: 12px 0 6px; font-size: 20px; font-weight: 600; }
    p { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.5; }
  }

  .logo { width: 40px; height: 40px; }
</style>