<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import { isPlausibleSha256Fingerprint, type SshProfile } from '../lib/types';
  import SshProfileForm from './SshProfileForm.svelte';

  let {
    profiles,
    canManage,
    onchanged
  }: {
    profiles: SshProfile[];
    canManage: boolean;
    onchanged: () => Promise<void> | void;
  } = $props();

  let error = $state('');
  let notice = $state('');
  let testingId = $state('');
  let copiedId = $state('');
  let showCreate = $state(false);
  let editing = $state<SshProfile | null>(null);
  let editOpen = $state(false);
  let wasEditOpen = false;
  $effect(() => {
    if (!editOpen && wasEditOpen) {
      wasEditOpen = false;
      editing = null;
    }
    if (editOpen) wasEditOpen = true;
  });
  let editName = $state('');
  let editFingerprint = $state('');
  let fingerprintChangedConfirmed = $state(false);
  let savingEdit = $state(false);

  const fingerprintChanged = $derived(
    !!editing && editFingerprint.trim() !== (editing.fingerprint ?? '')
  );

  function openEdit(p: SshProfile) {
    editing = p;
    editName = p.name;
    editFingerprint = p.fingerprint ?? '';
    fingerprintChangedConfirmed = false;
    error = '';
    editOpen = true;
  }

  async function saveEdit(ev: SubmitEvent) {
    ev.preventDefault();
    if (!editing || savingEdit) return;
    if (!isPlausibleSha256Fingerprint(editFingerprint)) {
      error = 'Enter a valid SHA256 host fingerprint.';
      return;
    }
    if (fingerprintChanged && !fingerprintChangedConfirmed) {
      error =
        'Confirm that you independently re-verified the changed fingerprint before saving.';
      return;
    }
    savingEdit = true;
    error = '';
    try {
      await api.updateProfile(editing.id, {
        name: editName.trim(),
        fingerprint: editFingerprint.trim()
      });
      editOpen = false;
      notice = 'Profile updated.';
      await onchanged();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Update failed';
    } finally {
      savingEdit = false;
    }
  }

  async function test(p: SshProfile) {
    testingId = p.id;
    error = '';
    notice = '';
    try {
      await api.testProfile(p.id);
      notice = `Connection test succeeded for “${p.name}”.`;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Connection test failed';
    } finally {
      testingId = '';
    }
  }

  async function copyPublicKey(p: SshProfile) {
    if (!p.public_key) return;
    try {
      await navigator.clipboard.writeText(p.public_key);
      copiedId = p.id;
    } catch {
      error =
        'Copy failed. Select the public key in the profile details and copy it manually.';
    }
  }

  async function remove(p: SshProfile) {
    if (
      !confirm(
        `Remove SFTP profile “${p.name}”? Sources using it will be blocked. This does not touch remote files.`
      )
    )
      return;
    error = '';
    try {
      await api.deleteProfile(p.id);
      notice = `Removed profile “${p.name}”.`;
      await onchanged();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Remove failed';
    }
  }
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if notice}<p role="status">{notice}</p>{/if}

<div class="header">
  <h4>SFTP profiles</h4>
  {#if canManage}
    <button type="button" class="primary" onclick={() => (showCreate = true)}>
      Add SFTP profile
    </button>
  {/if}
</div>

{#if profiles.length === 0}
  <p class="muted">
    No SFTP profiles yet. {#if canManage}Add one to create a managed, read-only
      connection.{:else}Remote connections are unavailable on this server.{/if}
  </p>
{:else}
  <ul class="profile-list">
    {#each profiles as p (p.id)}
      <li>
        <div class="profile-head">
          <strong>{p.name}</strong>
          {#if p.managed}<span class="badge">Managed</span>
          {:else}<span class="badge">Legacy · read-only</span>{/if}
        </div>
        <p class="muted">
          {p.user}@{p.host}:{p.port} · base <code>{p.base_path}</code>
        </p>
        {#if p.fingerprint}<p class="muted">
            Fingerprint <code>{p.fingerprint}</code>
          </p>{/if}
        {#if p.managed && p.public_key}
          <p class="muted">
            Public key <code class="key">{p.public_key}</code>
          </p>
        {/if}
        <div class="actions">
          <button
            type="button"
            onclick={() => test(p)}
            disabled={testingId === p.id}
          >
            {testingId === p.id ? 'Testing…' : 'Test connection'}
          </button>
          {#if p.managed && p.public_key}
            <button type="button" onclick={() => copyPublicKey(p)}>
              {copiedId === p.id ? 'Copied' : 'Copy public key'}
            </button>
          {/if}
          {#if p.managed}
            <button type="button" onclick={() => openEdit(p)}>Edit</button>
            <button type="button" class="danger" onclick={() => remove(p)}>
              Remove
            </button>
          {/if}
        </div>
        {#if !p.managed}
          <p class="muted">
            Legacy operator profile: selectable for sources, but its connection
            details are managed by the server operator.
          </p>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

{#if showCreate}
  <SshProfileForm
    onclose={() => (showCreate = false)}
    oncreated={() => void onchanged()}
  />
{/if}

{#if editing}
  <Modal bind:open={editOpen} title="Edit SFTP profile">
    <p class="muted">
      Only the name and pinned SHA256 fingerprint can be changed here. Host,
      port, user and base path are fixed at creation.
    </p>
    <form class="editor" onsubmit={saveEdit}>
      <label>Name * <input required bind:value={editName} /></label>
      <label>
        SHA256 host fingerprint *
        <input required bind:value={editFingerprint} />
      </label>
      {#if fingerprintChanged}
        <p class="warning" role="alert">
          This fingerprint differs from the pinned value
          <code>{editing.fingerprint ?? '(none)'}</code>. A changed host key
          blocks access until reviewed. Verify the new fingerprint independently
          through a separate trusted channel — do not accept it from the
          connection attempt alone.
        </p>
        <label class="check">
          <input type="checkbox" bind:checked={fingerprintChangedConfirmed} />
          I independently re-verified this changed fingerprint.
        </label>
      {/if}
      <div class="actions">
        <button type="submit" class="primary" disabled={savingEdit}>
          {savingEdit ? 'Saving…' : 'Save'}
        </button>
        <button type="button" onclick={() => (editOpen = false)}>Cancel</button>
      </div>
    </form>
  </Modal>
{/if}

<style>
  .header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .header h4 {
    margin: 0;
  }
  .profile-list {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 0.75rem;
  }
  .profile-list li {
    border: 1px solid var(--ts-border, #ccc);
    border-radius: 8px;
    padding: 0.75rem;
    display: grid;
    gap: 0.4rem;
  }
  .profile-list p {
    margin: 0;
  }
  .profile-head {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    flex-wrap: wrap;
  }
  .key {
    overflow-wrap: anywhere;
    font-size: 0.8rem;
  }
  .warning {
    border: 1px solid var(--ts-border, #ccc);
    border-radius: 8px;
    padding: 0.6rem;
  }
</style>
