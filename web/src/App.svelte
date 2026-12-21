<script lang="ts">
  import { onMount } from "svelte";
  import Sidebar from "./lib/components/Sidebar.svelte";
  import ToastContainer from "./lib/components/ToastContainer.svelte";
  import Devices from "./pages/Devices.svelte";
  import GeneralSettings from "./pages/settings/General.svelte";
  import StreamSettings from "./pages/settings/Stream.svelte";
  import AccountSettings from "./pages/settings/Account.svelte";
  import ServerSettings from "./pages/settings/Server.svelte";
  import About from "./pages/About.svelte";
  import Login from "./pages/auth/Login.svelte";
  import Setup from "./pages/auth/Setup.svelte";
  import Unlock from "./pages/auth/Unlock.svelte";
  import { app } from "./lib/stores/app.svelte";
  import Store from "./pages/Store.svelte";
  import { i18n } from "./lib/stores/i18n.svelte";

  onMount(() => {
    i18n.init();
    app.init();
  });
</script>

{#if app.route === "/login"}
  <Login />
{:else if app.route === "/setup"}
  <Setup />
{:else if app.route === "/unlock"}
  <Unlock />
{:else if app.ready}
  <div class="shell">
    <Sidebar />

    <div class="workspace">
      <header class="mobile-bar">
        <button
          class="menu-btn"
          onclick={() => (app.mobileMenuOpen = true)}
          aria-label="Menu"
        >
          <span class="icon">menu</span>
        </button>
        <span class="mobile-title">Scrmux</span>
      </header>

      <main class="content">
        {#if app.route === "/devices"}
          <Devices />
        {:else if app.route === "/store"}
          <Store />
        {:else if app.route === "/settings/general"}
          <section class="card">
            <GeneralSettings />
          </section>
        {:else if app.route === "/settings/stream"}
          <section class="card">
            <StreamSettings />
          </section>
        {:else if app.route === "/settings/account"}
          <section class="card">
            <AccountSettings />
          </section>
        {:else if app.route === "/settings/server"}
          <section class="card">
            <ServerSettings />
          </section>
        {:else if app.route === "/about"}
          <About />
        {/if}
      </main>
    </div>
  </div>
{/if}

<ToastContainer />

<style>
  .shell {
    display: flex;
    min-height: 100vh;
  }
  .workspace {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .mobile-bar {
    display: none;
    height: 56px;
    padding: 0 16px;
    align-items: center;
    gap: 12px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-sidebar);
  }
  .mobile-title {
    font-weight: 600;
    font-size: 16px;
  }

  .content {
    width: 100%;
    max-width: 1120px;
    margin: 0 auto;
    padding: 32px 28px;
  }
  @media (max-width: 768px) {
    .mobile-bar {
      display: flex;
    }
    .content {
      padding: 20px 16px;
    }
  }
</style>
