<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import {
    OS_PLATFORMS,
    platformLabel,
    type Account,
    type Collection,
    type Game,
    type Profile,
    type Role
  } from '../lib/types';
  import type { Syncer } from '../lib/sync';

  let {
    syncer,
    currentAccountId
  }: { syncer: Syncer; currentAccountId: string } = $props();

  let accounts = $state<Account[]>([]);
  let collections = $state<Collection[]>([]);
  let games = $state<Game[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');

  let createAccountOpen = $state(false);
  let newUsername = $state('');
  let newPassword = $state('');
  let newRole = $state<Role>('member');
  let creatingAccount = $state(false);
  let createAccountError = $state('');

  $effect(() => {
    if (!createAccountOpen) {
      newPassword = '';
      createAccountError = '';
    }
  });
  let editAccount = $state<Account | null>(null);
  let editAccountOpen = $state(false);
  $effect(() => {
    if (!editAccountOpen && editAccount) {
      void syncer.flush('account:' + editAccount.id);
      editAccount = null;
      resetPassword = '';
      resetNotice = '';
      resetError = '';
    }
  });
  let resetPassword = $state('');
  let resetting = $state(false);
  let resetError = $state('');
  let resetNotice = $state('');

  let createCollectionOpen = $state(false);
  let newCollectionName = $state('');
  let creatingCollection = $state(false);
  let createCollectionError = $state('');

  let editCollection = $state<Collection | null>(null);
  let editCollectionOpen = $state(false);
  $effect(() => {
    if (!editCollectionOpen && editCollection) {
      void syncer.flush('collection:' + editCollection.id);
      editCollection = null;
    }
  });

  async function load() {
    loading = true;
    error = '';
    try {
      const [access, list] = await Promise.all([
        api.getAccess(),
        api.listGames()
      ]);
      accounts = access.accounts ?? [];
      collections = access.collections ?? [];
      games = list ?? [];
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load access data';
    } finally {
      loading = false;
    }
  }
  $effect(() => void load());

  function passwordError(pw: string): string {
    const bytes = new TextEncoder().encode(pw).length;
    if (bytes < 12) return 'Password must be at least 12 bytes.';
    if (bytes > 72) return 'Password must be at most 72 bytes.';
    return '';
  }

  async function createAccount(ev: SubmitEvent) {
    ev.preventDefault();
    const err = passwordError(newPassword);
    if (err) {
      createAccountError = err;
      return;
    }
    creatingAccount = true;
    createAccountError = '';
    try {
      await api.createAccount({
        username: newUsername.trim(),
        password: newPassword,
        role: newRole
      });
      newUsername = '';
      newPassword = '';
      newRole = 'member';
      createAccountOpen = false;
      notice =
        'Account created. Assign collections to give members and curators access.';
      await load();
    } catch (e) {
      createAccountError = e instanceof Error ? e.message : 'Create failed';
    } finally {
      creatingAccount = false;
    }
  }

  function scheduleAccount(next: Account) {
    editAccount = next;
    accounts = accounts.map((a) => (a.id === next.id ? next : a));
    // Complete snapshot, serialized by the syncer; never includes a password.
    syncer.schedule(`account:${next.id}`, $state.snapshot(next), (p) =>
      api.updateAccount(next.id, p as Account)
    );
  }
  function patchAccount(patch: Partial<Account>) {
    if (!editAccount) return;
    scheduleAccount({ ...editAccount, ...patch });
  }
  function patchProfile(patch: Partial<Profile>) {
    if (!editAccount) return;
    scheduleAccount({
      ...editAccount,
      profile: { ...editAccount.profile, ...patch }
    });
  }
  async function resetAccountPassword() {
    if (!editAccount) return;
    const err = passwordError(resetPassword);
    if (err) {
      resetError = err;
      return;
    }
    resetting = true;
    resetError = '';
    resetNotice = '';
    try {
      // Explicit, separate from autosync drafts: password is never stored.
      const id = editAccount.id;
      await syncer.flush('account:' + id);
      if (syncer.status !== 'synced')
        throw new Error('Resolve pending edits first.');
      const current = (await api.getAccess()).accounts.find((a) => a.id === id);
      if (!current) throw new Error('Account unavailable');
      const updated = await api.updateAccount(id, {
        ...current,
        password: resetPassword
      });
      editAccount = updated;
      resetPassword = '';
      resetNotice = 'Password reset.';
      await load();
    } catch (e) {
      resetError = e instanceof Error ? e.message : 'Password reset failed';
    } finally {
      resetting = false;
    }
  }

  async function createCollection(ev: SubmitEvent) {
    ev.preventDefault();
    creatingCollection = true;
    createCollectionError = '';
    try {
      await api.createCollection({ name: newCollectionName.trim() });
      newCollectionName = '';
      createCollectionOpen = false;
      notice = 'Collection created. It is private until grants are assigned.';
      await load();
    } catch (e) {
      createCollectionError =
        e instanceof Error ? e.message : 'Create collection failed';
    } finally {
      creatingCollection = false;
    }
  }
  function scheduleCollection(next: Collection) {
    editCollection = next;
    collections = collections.map((c) => (c.id === next.id ? next : c));
    syncer.schedule(`collection:${next.id}`, $state.snapshot(next), (p) =>
      api.updateCollection(next.id, p as Collection)
    );
  }
  function toggleGame(c: Collection, gameId: string, on: boolean) {
    scheduleCollection({
      ...c,
      game_ids: on
        ? [...new Set([...c.game_ids, gameId])]
        : c.game_ids.filter((id) => id !== gameId)
    });
  }
  function setGrant(c: Collection, accountId: string, value: string) {
    const grants = { ...c.grants };
    if (value === 'unset') delete grants[accountId];
    else grants[accountId] = value as 'allow' | 'deny';
    scheduleCollection({ ...c, grants });
  }
  function grantValue(c: Collection, accountId: string) {
    return c.grants[accountId] ?? 'unset';
  }
</script>

{#if loading}<p class="muted" role="status">
    Loading accounts and collections…
  </p>
{:else if error}<p class="error" role="alert">{error}</p>
  <button type="button" onclick={() => void load()}>Retry</button>
{:else}
  {#if notice}<p role="status">{notice}</p>{/if}
  <div class="actions">
    <button
      type="button"
      class="primary"
      onclick={() => (createAccountOpen = true)}
    >
      Add account
    </button>
    <button
      type="button"
      class="primary"
      onclick={() => (createCollectionOpen = true)}
    >
      Add collection
    </button>
  </div>

  <h4>Accounts</h4>
  {#if accounts.length === 0}<p class="muted">No accounts yet.</p>
  {:else}
    <ul class="source-list">
      {#each accounts as a (a.id)}
        <li>
          <strong>{a.profile.display_name || a.username}</strong>
          <span class="muted">@{a.username}</span>
          <span class="badge">{a.role}</span>
          {#if a.disabled}<span class="badge">disabled</span>{/if}
          {#if a.id === currentAccountId}<span class="badge">you</span>{/if}
          <div class="actions">
            <button
              type="button"
              onclick={() => {
                editAccount = a;
                editAccountOpen = true;
              }}
            >
              Edit account
            </button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <h4>Collections</h4>
  {#if collections.length === 0}<p class="muted">
      No collections yet. New resources stay private until assigned.
    </p>
  {:else}
    <ul class="source-list">
      {#each collections as c (c.id)}
        <li>
          <strong>{c.name}</strong>
          <span class="muted">
            {c.game_ids.length} game{c.game_ids.length === 1 ? '' : 's'} · {Object.keys(
              c.grants
            ).length} grant{Object.keys(c.grants).length === 1 ? '' : 's'}
          </span>
          <div class="actions">
            <button
              type="button"
              onclick={() => {
                editCollection = c;
                editCollectionOpen = true;
              }}
            >
              Edit collection
            </button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
{/if}

{#if createAccountOpen}
  <Modal bind:open={createAccountOpen} title="Add account">
    {#if createAccountError}<p class="error" role="alert">
        {createAccountError}
      </p>{/if}
    <form onsubmit={createAccount}>
      <label>Username * <input required bind:value={newUsername} /></label>
      <label>
        Password * (12–72 bytes)
        <input
          type="password"
          required
          bind:value={newPassword}
          autocomplete="new-password"
        />
      </label>
      <label>
        Role
        <select bind:value={newRole} aria-label="Role">
          <option value="admin">Admin</option>
          <option value="curator">Curator</option>
          <option value="member">Member</option>
        </select>
      </label>
      <div class="actions">
        <button type="submit" class="primary" disabled={creatingAccount}>
          {creatingAccount ? 'Creating…' : 'Create account'}
        </button>
        <button type="button" onclick={() => (createAccountOpen = false)}>
          Cancel
        </button>
      </div>
    </form>
  </Modal>
{/if}

{#if editAccount}
  <Modal
    bind:open={editAccountOpen}
    title={`Edit account — ${editAccount.username}`}
  >
    {#if resetError}<p class="error" role="alert">{resetError}</p>{/if}
    {#if resetNotice}<p role="status">{resetNotice}</p>{/if}
    <p class="muted">Profile changes sync automatically.</p>
    <form class="editor" onsubmit={(e) => e.preventDefault()}>
      <label>
        Username
        <input
          value={editAccount.username}
          oninput={(e) => patchAccount({ username: e.currentTarget.value })}
        />
      </label>
      <label>
        Role
        <select
          value={editAccount.role}
          disabled={editAccount.id === currentAccountId}
          onchange={(e) =>
            patchAccount({ role: e.currentTarget.value as Role })}
          aria-label="Role"
        >
          <option value="admin">Admin</option>
          <option value="curator">Curator</option>
          <option value="member">Member</option>
        </select>
      </label>
      <label class="check">
        <input
          type="checkbox"
          checked={editAccount.disabled}
          disabled={editAccount.id === currentAccountId}
          onchange={(e) => patchAccount({ disabled: e.currentTarget.checked })}
        />
        Disabled
      </label>
      <label>
        Display name
        <input
          value={editAccount.profile.display_name}
          oninput={(e) => patchProfile({ display_name: e.currentTarget.value })}
        />
      </label>
      <label>
        Theme
        <select
          value={editAccount.profile.theme}
          onchange={(e) =>
            patchProfile({ theme: e.currentTarget.value as Profile['theme'] })}
          aria-label="Theme"
        >
          <option value="system">System</option>
          <option value="light">Light</option>
          <option value="dark">Dark</option>
        </select>
      </label>
      <label>
        Language
        <select
          value={editAccount.profile.language}
          onchange={(e) =>
            patchProfile({
              language: e.currentTarget.value as Profile['language']
            })}
          aria-label="Language"
        >
          <option value="en">English</option>
          <option value="de">Deutsch</option>
        </select>
      </label>
      <label>
        Default platform
        <select
          value={editAccount.profile.default_platform}
          onchange={(e) =>
            patchProfile({ default_platform: e.currentTarget.value })}
          aria-label="Default platform"
        >
          {#each OS_PLATFORMS as p (p)}<option value={p}>
              {platformLabel(p)}
            </option>{/each}
        </select>
      </label>
      <fieldset>
        <legend>Preferred platforms</legend>
        {#each OS_PLATFORMS as p (p)}
          <label class="check">
            <input
              type="checkbox"
              checked={editAccount.profile.preferred_platforms.includes(p)}
              onchange={(e) =>
                patchProfile({
                  preferred_platforms: e.currentTarget.checked
                    ? [...editAccount!.profile.preferred_platforms, p]
                    : editAccount!.profile.preferred_platforms.filter(
                        (x) => x !== p
                      )
                })}
            />
            {platformLabel(p)}
          </label>
        {/each}
      </fieldset>
      <label class="check">
        <input
          type="checkbox"
          checked={editAccount.profile.show_untested_first}
          onchange={(e) =>
            patchProfile({ show_untested_first: e.currentTarget.checked })}
        />
        Show untested first
      </label>
      <fieldset>
        <legend>Reset password</legend>
        <p class="muted">
          Resetting the password signs this account out on all devices.
        </p>
        <label>
          New password (12–72 bytes)
          <input
            type="password"
            bind:value={resetPassword}
            autocomplete="new-password"
          />
        </label>
        <div class="actions">
          <button
            type="button"
            class="primary"
            disabled={resetting || !resetPassword}
            onclick={() => void resetAccountPassword()}
          >
            {resetting ? 'Resetting…' : 'Reset password'}
          </button>
        </div>
      </fieldset>
      <div class="actions">
        <button type="button" onclick={() => (editAccountOpen = false)}>
          Done
        </button>
      </div>
    </form>
  </Modal>
{/if}

{#if createCollectionOpen}
  <Modal bind:open={createCollectionOpen} title="Add collection">
    {#if createCollectionError}<p class="error" role="alert">
        {createCollectionError}
      </p>{/if}
    <form onsubmit={createCollection}>
      <label>Name * <input required bind:value={newCollectionName} /></label>
      <div class="actions">
        <button type="submit" class="primary" disabled={creatingCollection}>
          {creatingCollection ? 'Creating…' : 'Create collection'}
        </button>
        <button type="button" onclick={() => (createCollectionOpen = false)}>
          Cancel
        </button>
      </div>
    </form>
  </Modal>
{/if}

{#if editCollection}
  <Modal
    bind:open={editCollectionOpen}
    title={`Edit collection — ${editCollection.name}`}
  >
    <p class="muted">
      Changes sync automatically. Deny overrides access from every other
      collection. Unset leaves other grants unchanged.
    </p>
    <form class="editor" onsubmit={(e) => e.preventDefault()}>
      <label>
        Name
        <input
          value={editCollection.name}
          oninput={(e) =>
            scheduleCollection({
              ...editCollection!,
              name: e.currentTarget.value
            })}
        />
      </label>
      <fieldset>
        <legend>Games</legend>
        {#if games.length === 0}<p class="muted">No games available.</p>
        {:else}
          {#each games as g (g.id)}
            <label class="check">
              <input
                type="checkbox"
                checked={editCollection.game_ids.includes(g.id)}
                onchange={(e) =>
                  toggleGame(editCollection!, g.id, e.currentTarget.checked)}
              />
              {g.title}
            </label>
          {/each}
        {/if}
      </fieldset>
      <fieldset>
        <legend>Grants</legend>
        {#if accounts.length === 0}<p class="muted">No accounts yet.</p>
        {:else}
          {#each accounts.filter((a) => a.role !== 'admin') as a (a.id)}
            <label>
              {a.username} ({a.role})
              <select
                value={grantValue(editCollection, a.id)}
                onchange={(e) =>
                  setGrant(editCollection!, a.id, e.currentTarget.value)}
                aria-label={`Grant for ${a.username}`}
              >
                <option value="unset">Unset</option>
                <option value="allow">Allow</option>
                <option value="deny">Deny</option>
              </select>
            </label>
          {/each}
        {/if}
      </fieldset>
      <div class="actions">
        <button type="button" onclick={() => (editCollectionOpen = false)}>
          Done
        </button>
      </div>
    </form>
  </Modal>
{/if}
