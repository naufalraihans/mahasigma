import { join } from 'node:path';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import type { Component } from 'svelte';
import { compile } from 'svelte/compiler';

const ROOT = join(import.meta.dir, '..');
const url = (path: string) => pathToFileURL(join(ROOT, path)).href;
const dataUrl = (code: string) => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`;
const icons = dataUrl(`const Icon = () => {};\n${['Check', 'Minus', 'X', 'CircleAlert'].map(n=>`export { Icon as ${n} };`).join('\n')}`);

/**
 * Bun memperlakukan .svelte sebagai string. Compiler yang sudah dipakai test
 * UserShell dipakai di sini agar komponen nyata menjadi fungsi SSR, bukan mock
 * halaman. Hanya renderer rich-text/ikon menjadi leaf stub; browser memverifikasi
 * rich HTML dan sanitasi sebenarnya.
 */
export async function loadSSR(path: string, replacements: Record<string, string> = {}): Promise<Component<any>> {
  const result = compile(readFileSync(join(ROOT, path), 'utf8'), {filename: path, generate: 'server'});
  let code = result.js.code;
  const mapping: Record<string, string> = {
    'svelte/internal/server': url('node_modules/svelte/src/internal/server/index.js'),
    'lucide-svelte': icons,
    ...replacements
  };
  code = code.replaceAll(/(from\s+)(['"])([^'"]+)\2/g, (all, start, quote, specifier) => `${start}${quote}${mapping[specifier] ?? specifier}${quote}`);
  const mod = await import(dataUrl(code));
  return mod.default;
}
