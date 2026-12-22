<script lang="ts">
  import { onMount } from 'svelte';
  import App from './App.svelte';
  import { api } from './lib/api';
  import type { Account } from './lib/types';

  let account = $state<Account | null>(null);
  let demo = $state(false);
  let loading = $state(true);
  let error = $state('');
  let username = $state('');
  let password = $state('');
  let submitting = $state(false);
  let pendingUser = $state('');

  async function loadSession() {
    loading = true;
    error = '';
    try {
      const s = await api.getSession();
      account = s.account;
      demo = s.demo;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Could not check your session';
    } finally {
      loading = false;
    }
  }
  onMount(() => void loadSession());

  async function signIn(user: string, pass: string) {
    if (submitting) return;
    submitting = true;
    pendingUser = user;
    error = '';
    try {
      const s = await api.login(user, pass);
      if (!s.account) {
        error = 'Sign-in did not return an account. Please try again.';
        return;
      }
      account = s.account;
      demo = s.demo;
      password = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Sign-in failed';
    } finally {
      submitting = false;
      pendingUser = '';
    }
  }
  async function submit(ev: SubmitEvent) {
    ev.preventDefault();
    await signIn(username.trim(), password);
  }
</script>

{#if account}
  {#key account.id}<App {account} />{/key}
{:else if loading}
  <main class="signin">
    <div class="signin-card" role="status">
      <img class="signin-mark" src="/arcade.svg" alt="" />
      <h1>Arcade</h1>
      <p class="muted">Checking your session…</p>
    </div>
  </main>
{:else}
  <main class="signin">
    <div class="signin-card">
      <header class="signin-brand">
        <img class="signin-mark" src="/arcade.svg" alt="" />
        <div>
          <h1>Arcade</h1>
          <span class="muted">tendstead</span>
        </div>
      </header>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#if demo}
        <h2>Explore the demo</h2>
        <p class="muted">
          Choose an account to see what each person can access.
        </p>
        <div class="demo-buttons">
          {#each [['admin', 'Admin', 'Manage access'], ['curator', 'Curator', 'Edit games'], ['member', 'Member', 'Family + Shared'], ['guest', 'Guest', 'Friends + Shared']] as [user, label, description] (user)}
            <button
              type="button"
              disabled={submitting}
              onclick={() => void signIn(user, '')}
            >
              <strong>
                {submitting && pendingUser === user ? 'Signing in…' : label}
              </strong>
              <span>{description}</span>
            </button>
          {/each}
        </div>
        <details>
          <summary>Sign in with a password</summary>{@render credentials()}
        </details>
      {:else}
        <h2>Sign in</h2>
        {@render credentials()}
      {/if}
      {#if error}<button
          type="button"
          class="linklike"
          onclick={() => void loadSession()}
        >
          Retry connection
        </button>{/if}
    </div>
  </main>
{/if}

{#snippet credentials()}
  <form onsubmit={submit}>
    <label>
      Username
      <input bind:value={username} autocomplete="username" required />
    </label>
    <label>
      Password
      <input
        type="password"
        bind:value={password}
        autocomplete="current-password"
        required
      />
    </label>
    <button type="submit" class="primary" disabled={submitting}>
      {submitting && pendingUser === username.trim()
        ? 'Signing in…'
        : 'Sign in'}
    </button>
  </form>
{/snippet}
