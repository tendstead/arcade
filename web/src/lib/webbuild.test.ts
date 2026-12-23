import { describe, expect, it } from 'vitest';
import {
  hostingRequirementRows,
  webBuildCompressionLabel,
  webBuildRuntimeLabel,
  webBuildThreadsLabel,
  webBuildWarnings,
  webBuildWasmLabel
} from './webbuild';
import type { WebBuild } from './types';

describe('web build hosting requirements', () => {
  it('labels declared runtimes and treats missing/unknown as undeclared', () => {
    expect(webBuildRuntimeLabel('html')).toBe('HTML / JavaScript');
    expect(webBuildRuntimeLabel('webgl')).toBe('WebGL');
    expect(webBuildRuntimeLabel('wasm')).toBe('WebAssembly');
    expect(webBuildRuntimeLabel('unity')).toBe('Unity Web');
    expect(webBuildRuntimeLabel('godot')).toBe('Godot');
    expect(webBuildRuntimeLabel(undefined)).toBe('Not declared');
    expect(webBuildRuntimeLabel('flash' as WebBuild['runtime'])).toBe(
      'Not declared'
    );
  });

  it('distinguishes unreported threads from no threads', () => {
    expect(webBuildThreadsLabel(undefined)).toBe('Not reported');
    expect(webBuildThreadsLabel(false)).toBe('No threads declared');
    expect(webBuildThreadsLabel(true)).toContain('cross-origin isolation');
  });

  it('labels detected compression without inventing formats', () => {
    expect(webBuildCompressionLabel(undefined)).toBe('Not reported');
    expect(webBuildCompressionLabel([])).toBe('None detected');
    expect(webBuildCompressionLabel(['gzip', 'br'])).toBe('gzip, Brotli (br)');
    expect(webBuildCompressionLabel(['br'])).toBe('Brotli (br)');
    expect(
      webBuildCompressionLabel([
        'zstd' as NonNullable<WebBuild['compression']>[number]
      ])
    ).toBe('Unrecognised format reported');
  });

  it('distinguishes unreported Wasm from no Wasm', () => {
    expect(webBuildWasmLabel(undefined)).toBe('Not reported');
    expect(webBuildWasmLabel(false)).toBe('No Wasm detected');
    expect(webBuildWasmLabel(true)).toBe('Wasm detected');
  });

  it('builds rows in display order for a fully reported build', () => {
    expect(
      hostingRequirementRows({
        runtime: 'unity',
        threads: true,
        compression: ['br'],
        has_wasm: true
      })
    ).toEqual([
      { label: 'Declared runtime', value: 'Unity Web' },
      {
        label: 'Worker isolation',
        value: 'Threads declared — requires cross-origin isolation (COOP/COEP)'
      },
      { label: 'Detected compression', value: 'Brotli (br)' },
      { label: 'Wasm', value: 'Wasm detected' }
    ]);
  });

  it('reports every field as unknown for a bare build', () => {
    expect(hostingRequirementRows({})).toEqual([
      { label: 'Declared runtime', value: 'Not declared' },
      { label: 'Worker isolation', value: 'Not reported' },
      { label: 'Detected compression', value: 'Not reported' },
      { label: 'Wasm', value: 'Not reported' }
    ]);
  });

  it('trims and de-duplicates warnings, dropping blanks', () => {
    expect(
      webBuildWarnings({
        warnings: [' Missing entry page ', '', 'Missing entry page', '  ']
      })
    ).toEqual(['Missing entry page']);
    expect(webBuildWarnings({})).toEqual([]);
    expect(webBuildWarnings({ warnings: undefined })).toEqual([]);
  });
});
