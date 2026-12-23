<script lang="ts">
  import { api } from '../lib/api';
  import {
    atBackupLimit,
    formatBackupDate,
    formatBackupSize,
    isBackupConflict,
    isValidDeviceLabel,
    normalizeDeviceLabel,
    parseExportedSave,
    SERVER_BACKUP_MAX_BYTES,
    SERVER_BACKUP_MAX_DEVICE_CHARS,
    SERVER_BACKUPS_NOTE
  } from '../lib/serverbackups';
  import type { ServerBackups } from '../lib/types';

  let { gameId }: { gameId: string } = $props();

  let data = $state<ServerBackups | null>(null);
  let loading = $state(false);
  let busy = $state(false);
  let error = $state('');
  let conflict = $state(false);
  let loaded = $state(false);
  let device = $state('');
  let consent = $state(false);
  let parsedSave = $state<Record<string, unknown> | null>(null);
  let fileName = $state('');
  let fileInput: HTMLInputElement | null = $state(null);

  async function load() {
    resetUpload();
    data = null;
    loading = true;
    error = '';
    conflict = false;
    try {
      data = await api.listServerBackups(gameId);
      loaded = true;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Could not load backups.';
    } finally {
      loading = false;
    }
  }

  function onToggle(event: Event) {
    if ((event.currentTarget as HTMLDetailsElement).open && !loaded && !loading)
      void load();
  }

  function resetUpload() {
    consent = false;
    parsedSave = null;
    fileName = '';
    if (fileInput) fileInput.value = '';
  }

  async function onFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    resetUpload();
    if (!file) return;
    if (file.size > SERVER_BACKUP_MAX_BYTES) {
      error = 'Save file is larger than 4096 bytes.';
      return;
    }
    try {
      const parsed = parseExportedSave(await file.text());
      if (!parsed.ok) {
        error = parsed.error;
        return;
      }
      parsedSave = parsed.save;
      fileName = file.name;
      error = '';
    } catch {
      error = 'Could not read the save file.';
    }
  }

  async function upload() {
    if (conflict || !data || !parsedSave || !consent || busy) return;
    if (!isValidDeviceLabel(device)) {
      error = `Device label must be at most ${SERVER_BACKUP_MAX_DEVICE_CHARS} characters.`;
      return;
    }
    busy = true;
    error = '';
    try {
      const label = normalizeDeviceLabel(device);
      data = await api.uploadServerBackup(gameId, {
        revision: data.revision,
        consent: true,
        ...(label ? { device: label } : {}),
        save: parsedSave
      });
      resetUpload();
    } catch (e) {
      if (isBackupConflict(e)) {
        conflict = true;
        resetUpload();
        error =
          'Backups changed elsewhere. Reload, then choose a save and consent again.';
      } else {
        error = e instanceof Error ? e.message : 'Upload failed.';
      }
    } finally {
      busy = false;
    }
  }

  async function remove(itemId: string) {
    if (conflict || !data || busy) return;
    if (!confirm('Delete this server backup? This cannot be undone.')) return;
    busy = true;
    error = '';
    try {
      data = await api.deleteServerBackup(gameId, itemId, data.revision);
    } catch (e) {
      if (isBackupConflict(e)) {
        conflict = true;
        resetUpload();
        error =
          'Backups changed elsewhere. Reload, then try again with fresh consent.';
      } else {
        error = e instanceof Error ? e.message : 'Delete failed.';
      }
    } finally {
      busy = false;
    }
  }
</script>

<details class="backups" ontoggle={onToggle}>
  <summary>Server backups</summary>
  <p class="muted">
    Use <strong>Manage saves</strong> to export a save, then choose the exported
    file below. Download a backup, then import it via
    <strong>Manage saves</strong> to restore. {SERVER_BACKUPS_NOTE}
  </p>
  {#if loading}
    <p role="status">Loading backups…</p>
  {:else if error && !data}
    <p role="alert" class="error">{error}</p>
    <button type="button" onclick={() => void load()}>Reload</button>
  {:else if data}
    {#if conflict}
      <p role="alert" class="error">{error}</p>
      <button type="button" onclick={() => void load()}>Reload backups</button>
    {:else if error}
      <p role="alert" class="error">{error}</p>
    {/if}
    {#if data.items.length === 0}
      <p class="muted">No server backups yet.</p>
    {:else}
      <ul class="backup-list">
        {#each data.items as item (item.id)}
          <li>
            <span>
              <strong>{item.device || 'Unknown device'}</strong>
              <span class="muted">
                · {formatBackupDate(item.created_at)} · {formatBackupSize(
                  item.size
                )}
              </span>
            </span>
            <span class="actions">
              <a
                class="btn"
                href={api.serverBackupDownloadUrl(gameId, item.id)}
                download
              >
                Download
              </a>
              <button
                type="button"
                class="danger"
                onclick={() => void remove(item.id)}
                disabled={busy}
              >
                Delete
              </button>
            </span>
          </li>
        {/each}
      </ul>
      <p class="muted">
        {data.items.length} of 10 backups.
        {#if atBackupLimit(data.items.length)}Delete one before uploading.{/if}
      </p>
    {/if}
    <form
      onsubmit={(e) => {
        e.preventDefault();
        void upload();
      }}
    >
      <label>
        Device label (optional, max {SERVER_BACKUP_MAX_DEVICE_CHARS} characters)
        <input
          type="text"
          bind:value={device}
          maxlength={SERVER_BACKUP_MAX_DEVICE_CHARS}
          autocomplete="off"
        />
      </label>
      <label>
        Exported save (JSON, max {SERVER_BACKUP_MAX_BYTES} bytes)
        <input
          bind:this={fileInput}
          type="file"
          disabled={busy || conflict}
          accept=".json,application/json"
          onchange={onFile}
        />
      </label>
      {#if fileName}<p class="muted">Selected {fileName}</p>{/if}
      <label class="check">
        <input
          type="checkbox"
          disabled={!parsedSave || busy || conflict}
          bind:checked={consent}
        />
        <span>
          I consent to storing this save on the server for this account and
          game.
        </span>
      </label>
      <div class="actions">
        <button
          type="submit"
          disabled={conflict ||
            busy ||
            !consent ||
            !parsedSave ||
            atBackupLimit(data.items.length)}
        >
          {busy ? 'Uploading…' : 'Upload backup'}
        </button>
        <button type="button" onclick={() => void load()} disabled={busy}>
          Refresh
        </button>
      </div>
    </form>
  {/if}
</details>

<style>
  .backups {
    margin-top: 1rem;
    border: 1px solid var(--ts-border, #ccc);
    border-radius: 8px;
    padding: 0.75rem;
  }
  .backups summary {
    font-weight: 600;
    cursor: pointer;
  }
  .backup-list {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 0.5rem;
  }
  .backup-list li {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1rem;
    align-items: center;
    justify-content: space-between;
    border-bottom: 1px solid var(--ts-border, #ddd);
    padding-bottom: 0.5rem;
  }
  .backups input,
  .backup-list li > span {
    max-width: 100%;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .backups form {
    margin-top: 0.75rem;
  }
</style>
