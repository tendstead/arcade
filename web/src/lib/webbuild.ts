import type { WebBuild, WebBuildCompression, WebBuildRuntime } from './types';

const RUNTIME_LABELS: Record<WebBuildRuntime, string> = {
  html: 'HTML / JavaScript',
  webgl: 'WebGL',
  wasm: 'WebAssembly',
  unity: 'Unity Web',
  godot: 'Godot'
};

const COMPRESSION_LABELS: Record<WebBuildCompression, string> = {
  gzip: 'gzip',
  br: 'Brotli (br)'
};

/** Declared runtime, or an explicit unknown when the server did not report one. */
export function webBuildRuntimeLabel(runtime?: WebBuildRuntime): string {
  if (!runtime) return 'Not declared';
  return RUNTIME_LABELS[runtime] ?? 'Not declared';
}

/**
 * Worker-thread declaration. Threads need cross-origin isolation
 * (COOP/COEP); an unreported value is unknown, not "no threads".
 */
export function webBuildThreadsLabel(threads?: boolean): string {
  if (threads === undefined) return 'Not reported';
  return threads
    ? 'Threads declared — requires cross-origin isolation (COOP/COEP)'
    : 'No threads declared';
}

/** Detected compression formats, preserving the server's order. */
export function webBuildCompressionLabel(
  compression?: WebBuildCompression[]
): string {
  if (compression === undefined) return 'Not reported';
  const known = compression
    .map((c) => COMPRESSION_LABELS[c])
    .filter((label): label is string => label !== undefined);
  if (known.length > 0) return known.join(', ');
  return compression.length > 0
    ? 'Unrecognised format reported'
    : 'None detected';
}

/** Wasm detection status; unreported is unknown, not "no Wasm". */
export function webBuildWasmLabel(hasWasm?: boolean): string {
  if (hasWasm === undefined) return 'Not reported';
  return hasWasm ? 'Wasm detected' : 'No Wasm detected';
}

/** Trimmed, de-duplicated server-reported packaging warnings. */
export function webBuildWarnings(build: Pick<WebBuild, 'warnings'>): string[] {
  const seen = new Set<string>();
  for (const warning of build.warnings ?? []) {
    const trimmed = warning.trim();
    if (trimmed) seen.add(trimmed);
  }
  return [...seen];
}

export interface HostingRequirementRow {
  label: string;
  value: string;
}

/** Compact rows for the hosting-requirements panel, in display order. */
export function hostingRequirementRows(
  build: Pick<WebBuild, 'runtime' | 'threads' | 'compression' | 'has_wasm'>
): HostingRequirementRow[] {
  return [
    { label: 'Declared runtime', value: webBuildRuntimeLabel(build.runtime) },
    { label: 'Worker isolation', value: webBuildThreadsLabel(build.threads) },
    {
      label: 'Detected compression',
      value: webBuildCompressionLabel(build.compression)
    },
    { label: 'Wasm', value: webBuildWasmLabel(build.has_wasm) }
  ];
}
