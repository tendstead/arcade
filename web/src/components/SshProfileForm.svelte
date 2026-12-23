<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import { isPlausibleSha256Fingerprint, type SshProfile } from '../lib/types';

  let {
    onclose,
    oncreated
  }: {
    onclose: () => void;
    oncreated: (p: SshProfile) => void;
  } = $props();

  const returnFocus =
    typeof document !== 'undefined'
      ? (document.activeElement as HTMLElement | null)
      : null;
  let open = $state(true);
  let wasOpen = true;
  $effect(() => {
    if (!open && wasOpen) {
      wasOpen = false;
      onclose();
    }
  });

  let name = $state('');
  let host = $state('');
  let port = $state(22);
  let user = $state('');
  let basePath = $state('');
  let fingerprint = $state('');
  let error = $state('');
  let submitting = $state(false);
  let created = $state<SshProfile | null>(null);
  let testing = $state(false);
  let testMessage = $state('');
  let copied = $state(false);

  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting || created) return;
    if (!isPlausibleSha256Fingerprint(fingerprint)) {
      error =
        'Enter the SHA256 host fingerprint, for example SHA256: followed by 43 characters without padding. Verify it independently before saving.';
      return;
    }
    if (!basePath.startsWith('/')) {
      error = 'Remote base path must be absolute (start with /).';
      return;
    }
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      error = 'Port must be between 1 and 65535.';
      return;
    }
    submitting = true;
    error = '';
    try {
      created = await api.createProfile({
        name: name.trim(),
        host: host.trim(),
        port,
        user: user.trim(),
        base_path: basePath.trim(),
        fingerprint: fingerprint.trim()
      });
      oncreated(created);
    } catch (e) {
      error = e instanceof Error ? e.message : 'Create failed';
    } finally {
      submitting = false;
    }
  }

  async function testCreated() {
    if (!created || testing) return;
    testing = true;
    testMessage = '';
    error = '';
    try {
      await api.testProfile(created.id);
      testMessage =
        'Connection test succeeded. The server could reach this host with the pinned fingerprint.';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Connection test failed';
    } finally {
      testing = false;
    }
  }

  async function copyPublicKey() {
    if (!created?.public_key) return;
    try {
      await navigator.clipboard.writeText(created.public_key);
      copied = true;
    } catch {
      error = 'Copy failed. Select the public key text and copy it manually.';
    }
  }
</script>

<Modal
  bind:open
  title="Add SFTP profile"
  returnFocus={returnFocus ?? undefined}
>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if testMessage}<p role="status">{testMessage}</p>{/if}
  {#if !created}
    <p class="muted">
      Creating a profile does <strong>not</strong> connect. The server generates a
      dedicated key pair and keeps the private key server-side. Only the public key
      is shown here. No password or private key is entered.
    </p>
    <ol class="steps">
      <li>
        <strong>Verify the fingerprint independently.</strong> Obtain the server’s
        SHA256 host fingerprint through a separate trusted channel (for example, from
        the server administrator) and compare it character-for-character. Do not trust
        a fingerprint shown only by the first connection attempt.
      </li>
      <li>
        <strong>Install the generated public key</strong> for a read-only remote
        account, then press <strong>Test connection</strong> explicitly.
      </li>
    </ol>
    <form class="editor" onsubmit={create}>
      <label>
        Name * <input required bind:value={name} placeholder="e.g. Home NAS" />
      </label>
      <label>
        Host * <input
          required
          bind:value={host}
          placeholder="nas.example.test"
        />
      </label>
      <label>
        Port * <input
          type="number"
          min="1"
          max="65535"
          required
          bind:value={port}
        />
      </label>
      <label>
        Remote user * <input
          required
          bind:value={user}
          placeholder="arcade-readonly"
        />
      </label>
      <label>
        Remote base path * <input
          required
          bind:value={basePath}
          placeholder="/games"
        />
      </label>
      <label>
        SHA256 host fingerprint *
        <input
          required
          bind:value={fingerprint}
          placeholder="SHA256:…"
          aria-describedby="fingerprint-help"
        />
        <span id="fingerprint-help" class="muted">
          Verify this independently before saving. A changed fingerprint blocks
          access until reviewed.
        </span>
      </label>
      <div class="actions">
        <button type="submit" class="primary" disabled={submitting}>
          {submitting ? 'Creating…' : 'Create profile'}
        </button>
        <button type="button" onclick={() => (open = false)}>Cancel</button>
      </div>
    </form>
  {:else}
    <p role="status">
      Profile “{created.name}” created. The public key is ready.
    </p>
    {#if created.public_key}
      <label>
        Generated public key — install this for the read-only remote account
        <textarea
          readonly
          rows="3"
          value={created.public_key}
          aria-label="Generated public key"></textarea>
      </label>
      <div class="actions">
        <button type="button" onclick={copyPublicKey}>
          {copied ? 'Copied' : 'Copy public key'}
        </button>
      </div>
    {:else}
      <p class="muted">
        The server did not return a public key for this profile.
      </p>
    {/if}
    <p class="muted">
      Install the public key on the remote host for a read-only account, then
      test explicitly. Arcade never asks for a password or private key.
    </p>
    <div class="actions">
      <button type="button" onclick={testCreated} disabled={testing}>
        {testing ? 'Testing…' : 'Test connection'}
      </button>
      <button type="button" class="primary" onclick={() => (open = false)}>
        Done
      </button>
    </div>
  {/if}
</Modal>

<style>
  .steps {
    margin: 0.5rem 0 1rem;
    padding-left: 1.25rem;
    display: grid;
    gap: 0.4rem;
  }
  textarea {
    font-family: ui-monospace, monospace;
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
</style>
