// Disposable browser test files only. No engine distribution is bundled.
import { writeFileSync } from 'node:fs';
import { gzipSync, brotliCompressSync } from 'node:zlib';

const dir = '/tmp/fixture-build/';
const wasm = Uint8Array.from([0,97,115,109,1,0,0,0]);
writeFileSync(dir+'runtime.wasm',wasm);
writeFileSync(dir+'runtime.wasm.gz',gzipSync(wasm));
writeFileSync(dir+'runtime.wasm.br',brotliCompressSync(wasm));
writeFileSync(dir+'runtime.pck','pack');
writeFileSync(dir+'runtime.data.br',brotliCompressSync('data'));
writeFileSync(dir+'worker.js','postMessage(typeof SharedArrayBuffer)');
