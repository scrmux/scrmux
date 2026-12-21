<script lang="ts">
  import { slide } from "svelte/transition";
  import { app, type ConsoleRoute } from "../stores/app.svelte";
  import { i18n } from "../stores/i18n.svelte";

  let settingsExpanded = $state(true);
  let isSettingsActive = $derived(app.route.startsWith("/settings/"));

  function go(r: ConsoleRoute) {
    app.navigate(r);
  }
</script>

{#if app.mobileMenuOpen}
  <button
    type="button"
    class="backdrop"
    aria-label="Close menu"
    onclick={() => (app.mobileMenuOpen = false)}
  ></button>
{/if}

<aside class={["sidebar", { open: app.mobileMenuOpen }]}>
  <div class="brand">
    <img src="/static/favicon/logo.svg" alt="Scrmux" class="logo" />
    <span>Scrmux</span>
  </div>

  <nav class="nav">
    <button
      class={["nav-item", { active: app.route === "/devices" }]}
      onclick={() => go("/devices")}
    >
      <span class="icon">devices</span>
      <span>{i18n.t("nav.devices")}</span>
    </button>

    <button
      class={["nav-item", { active: app.route === "/store" }]}
      onclick={() => go("/store")}
    >
      <span class="icon">extension</span>
      <span>{i18n.t("nav.store")}</span>
    </button>

    <div class="nav-group">
      <button
        class={["nav-item", { active: isSettingsActive && !settingsExpanded }]}
        onclick={() => (settingsExpanded = !settingsExpanded)}
      >
        <span class="icon">settings</span>
        <span class="label">{i18n.t("nav.settings")}</span>
        <span class={["icon chevron", { rotated: settingsExpanded }]}>
          expand_more
        </span>
      </button>

      {#if settingsExpanded}
        <div class="sub-nav" transition:slide={{ duration: 150 }}>
          <button
            class={["sub-item", { active: app.route === "/settings/general" }]}
            onclick={() => go("/settings/general")}
          >
            {i18n.t("nav.settings_general")}
          </button>
          <button
            class={["sub-item", { active: app.route === "/settings/stream" }]}
            onclick={() => go("/settings/stream")}
          >
            {i18n.t("nav.settings_stream")}
          </button>
          {#if app.canManageAccount}
            <button
              class={[
                "sub-item",
                { active: app.route === "/settings/account" },
              ]}
              onclick={() => go("/settings/account")}
            >
              {i18n.t("nav.settings_account")}
            </button>
            <button
              type="button"
              class={["sub-item", { active: app.route === "/settings/server" }]}
              onclick={() => go("/settings/server")}
            >
              {i18n.t("nav.settings_server")}
            </button>
          {/if}
        </div>
      {/if}
    </div>

    <button
      type="button"
      class={["nav-item", { active: app.route === "/about" }]}
      onclick={() => go("/about")}
    >
      <span class="icon">info</span>
      <span>{i18n.t("nav.about")}</span>
    </button>
  </nav>

  <footer class="sidebar-footer">
    {#if app.canManageAccount}
      <button class="nav-item logout" onclick={() => app.logout()}>
        <span class="icon">logout</span>
        <span>{i18n.t("nav.logout")}</span>
      </button>
    {/if}
  </footer>
</aside>

<style>
  .sidebar {
    width: var(--sidebar-width);
    height: 100vh;
    position: sticky;
    top: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg-sidebar);
    border-right: 1px solid var(--border);
    padding: 16px 12px;
    flex-shrink: 0;
    z-index: 40;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px 10px 20px;
    font-size: 17px;
    font-weight: 600;
  }

  .logo {
    width: 26px;
    height: 26px;
  }

  .nav {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    overflow-y: auto;
  }

  .nav-item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 9px 12px;
    border-radius: var(--radius-md);
    font-size: 14px;
    color: var(--text-secondary);
    transition:
      background-color 0.15s,
      color 0.15s;

    &:hover {
      background: var(--bg-hover);
      color: var(--text-primary);
    }
    &.active {
      background: var(--accent-soft);
      color: var(--accent);
      font-weight: 500;
    }
  }

  .label {
    flex: 1;
    text-align: left;
  }
  .chevron {
    font-size: 18px;
    transition: transform 0.15s;
    &.rotated {
      transform: rotate(180deg);
    }
  }

  .sub-nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 4px 0 4px 32px;
  }

  .sub-item {
    text-align: left;
    padding: 7px 10px;
    border-radius: 8px;
    font-size: 13px;
    color: var(--text-secondary);

    &:hover {
      background: var(--bg-hover);
      color: var(--text-primary);
    }
    &.active {
      color: var(--accent);
      background: var(--accent-soft);
      font-weight: 500;
    }
  }

  .sidebar-footer {
    border-top: 1px solid var(--border);
    padding-top: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .backdrop {
    display: none;
  }

  @media (max-width: 768px) {
    .sidebar {
      position: fixed;
      left: 0;
      transform: translateX(-100%);
      transition: transform 0.2s ease;
      &.open {
        transform: translateX(0);
      }
    }
    .backdrop {
      display: block;
      position: fixed;
      inset: 0;
      background: rgba(0, 0, 0, 0.5);
      z-index: 30;
    }
  }
</style>
