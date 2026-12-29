import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import type { Component } from 'svelte';
import { compile } from 'svelte/compiler';
import { render } from 'svelte/server';

const APP_ROOT = join(import.meta.dir, '..');
const FULL_COLOR_MARK = '/brand/mahasigma-mark-512.png';

interface ShellProps {
  user: { name: string; email: string };
  activeNav: 'dashboard';
  onLogout: () => void;
  children: (renderer: { push: (html: string) => void }) => void;
}

type ShellComponent = Component<ShellProps>;
let shellModule: Promise<ShellComponent> | undefined;

function readAppFile(relativePath: string): string {
  return readFileSync(join(APP_ROOT, relativePath), 'utf8');
}

function appFileUrl(relativePath: string): string {
  return pathToFileURL(join(APP_ROOT, relativePath)).href;
}

function dataModuleUrl(code: string): string {
  return `data:text/javascript;base64,${Buffer.from(code, 'utf8').toString('base64')}`;
}

function compileBrandMark(): string {
  const compiled = compile(readAppFile('src/lib/shared/components/BrandMark.svelte'), {
    generate: 'server',
    filename: 'BrandMark.svelte'
  });
  const serverInternal = appFileUrl('node_modules/svelte/src/internal/server/index.js');
  return dataModuleUrl(
    compiled.js.code.replace("'svelte/internal/server'", `'${serverInternal}'`)
  );
}

async function loadUserShell(): Promise<ShellComponent> {
  shellModule ??= (async () => {
    const compiled = compile(readAppFile('src/lib/user/components/UserShell.svelte'), {
      generate: 'server',
      filename: 'UserShell.svelte'
    });
    const iconNames = [
      'LayoutDashboard',
      'ListChecks',
      'LogOut',
      'Menu',
      'PanelLeftClose',
      'PanelLeftOpen',
      'ReceiptText',
      'UserRound',
      'X'
    ];
    const iconModule = dataModuleUrl(
      `const Icon = (renderer) => renderer.push('<svg aria-hidden="true"></svg>');\n${iconNames
        .map((name) => `export { Icon as ${name} };`)
        .join('\n')}`
    );
    const replacements: Record<string, string> = {
      'svelte/internal/server': appFileUrl('node_modules/svelte/src/internal/server/index.js'),
      'lucide-svelte': iconModule,
      '#lib/shared/components/BrandMark.svelte': compileBrandMark(),
      '#lib/user/helpers.ts': appFileUrl('src/lib/user/helpers.ts'),
      '#lib/user/nav-collapse.ts': appFileUrl('src/lib/user/nav-collapse.ts'),
      '#lib/user/nav.ts': appFileUrl('src/lib/user/nav.ts')
    };
    let code = compiled.js.code;
    for (const [specifier, replacement] of Object.entries(replacements)) {
      code = code.replace(`'${specifier}'`, `'${replacement}'`);
    }
    const mod = (await import(dataModuleUrl(code))) as { default: ShellComponent };
    return mod.default;
  })();
  return shellModule;
}

async function renderShell(collapsed: boolean): Promise<string> {
  const previousWindow = Object.getOwnPropertyDescriptor(globalThis, 'window');
  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: { localStorage: { getItem: () => (collapsed ? '1' : null) } }
  });
  try {
    const component = await loadUserShell();
    return render(component, {
      props: {
        user: { name: 'User Mock', email: 'mock@example.invalid' },
        activeNav: 'dashboard',
        onLogout: () => {},
        children: (renderer) => renderer.push('<p>Konten mock</p>')
      }
    }).body;
  } finally {
    if (previousWindow) Object.defineProperty(globalThis, 'window', previousWindow);
    else Reflect.deleteProperty(globalThis, 'window');
  }
}

function renderedAside(html: string): string {
  const aside = html.match(/<aside\b[\s\S]*?<\/aside>/)?.[0];
  expect(aside).toBeDefined();
  return aside ?? '';
}

function renderedImageAttributes(aside: string): Record<string, string> {
  const images = aside.match(/<img\b[^>]*>/g) ?? [];
  expect(images).toHaveLength(1);
  const image = images[0];
  if (!image) throw new Error('Logo desktop tidak ditemukan pada output SSR');
  const attributes: Record<string, string> = {};
  for (const match of image.matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/g)) {
    attributes[match[1]] = match[2] ?? '';
  }
  return attributes;
}

function pngDimensions(bytes: Uint8Array): { width: number; height: number } {
  expect([...bytes.subarray(0, 8)]).toEqual([137, 80, 78, 71, 13, 10, 26, 10]);
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  return { width: view.getUint32(16), height: view.getUint32(20) };
}

describe('UserShell memakai logo penuh warna yang sama dengan favicon', () => {
  test('expanded: SSR merender mark penuh warna 32px dan state navigasi terbuka', async () => {
    const aside = renderedAside(await renderShell(false));
    const image = renderedImageAttributes(aside);
    expect(aside).toContain('data-collapsed="false"');
    expect(aside).toContain('aria-label="Ciutkan navigasi"');
    expect(aside).toContain('aria-expanded="true"');
    expect(aside).toContain('aria-label="Beranda Mahasigma"');
    expect(image).toMatchObject({
      src: FULL_COLOR_MARK,
      width: '32',
      height: '32',
      alt: 'Mahasigma',
      loading: 'eager'
    });
    expect(image['aria-hidden']).toBeUndefined();
  });

  test('collapsed: SSR merender mark penuh warna 28px tanpa mengubah target 44px', async () => {
    const aside = renderedAside(await renderShell(true));
    const image = renderedImageAttributes(aside);
    expect(aside).toContain('data-collapsed="true"');
    expect(aside).toContain('aria-label="Buka navigasi"');
    expect(aside).toContain('aria-expanded="false"');
    expect(aside).toContain('class="inline-flex size-11 shrink-0 items-center justify-center');
    expect(image).toMatchObject({
      src: FULL_COLOR_MARK,
      width: '28',
      height: '28',
      alt: '',
      loading: 'eager',
      'aria-hidden': 'true'
    });
  });

  test('favicon SVG dan PNG 32px identik; mark penuh warna tetap aset PNG 512px persegi', () => {
    const appHtml = readAppFile('src/app.html');
    expect(appHtml).toMatch(
      /<link rel="icon" type="image\/svg\+xml" href="\/favicon\.svg"\s*\/>/
    );
    expect(appHtml).toContain('sizes="32x32" href="/icon-32x32.png"');

    const faviconSvg = readAppFile('static/favicon.svg');
    const embedded = faviconSvg.match(/href="data:image\/png;base64,([A-Za-z0-9+/=]+)"/);
    expect(embedded).not.toBeNull();
    const faviconBytes = Buffer.from(embedded?.[1] ?? '', 'base64');
    const iconBytes = readFileSync(join(APP_ROOT, 'static/icon-32x32.png'));
    expect(faviconBytes.equals(iconBytes)).toBe(true);
    expect(pngDimensions(faviconBytes)).toEqual({ width: 32, height: 32 });

    const fullColorBytes = readFileSync(join(APP_ROOT, `static${FULL_COLOR_MARK}`));
    expect(pngDimensions(fullColorBytes)).toEqual({ width: 512, height: 512 });
  });
});
