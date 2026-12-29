import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import {
  USER_NAV_ASIDE_WIDTH,
  USER_NAV_COLLAPSED_STORAGE_KEY,
  readUserNavCollapsed,
  userNavAsideWidthClass,
  userNavToggleLabel,
  writeUserNavCollapsed
} from '#lib/user/nav-collapse.ts';

describe('state ciut sidebar user', () => {
  test('key localStorage dan kelas lebar konsisten', () => {
    expect(USER_NAV_COLLAPSED_STORAGE_KEY).toBe('mahasigma:user-nav-collapsed');
    expect(USER_NAV_ASIDE_WIDTH).toEqual({ expanded: 'lg:w-64', collapsed: 'lg:w-20' });
    expect(userNavAsideWidthClass(false)).toBe('lg:w-64');
    expect(userNavAsideWidthClass(true)).toBe('lg:w-20');
  });

  test('label tombol toggle sesuai state', () => {
    expect(userNavToggleLabel(false)).toBe('Ciutkan navigasi');
    expect(userNavToggleLabel(true)).toBe('Buka navigasi');
  });

  test('baca/tulis localStorage aman untuk storage normal, kosong, dan error', () => {
    const memory = new Map<string, string>();
    const storage = {
      getItem: (key: string) => memory.get(key) ?? null,
      setItem: (key: string, value: string) => {
        memory.set(key, value);
      }
    };

    expect(readUserNavCollapsed(storage)).toBe(false);
    writeUserNavCollapsed(true, storage);
    expect(memory.get(USER_NAV_COLLAPSED_STORAGE_KEY)).toBe('1');
    expect(readUserNavCollapsed(storage)).toBe(true);
    writeUserNavCollapsed(false, storage);
    expect(memory.get(USER_NAV_COLLAPSED_STORAGE_KEY)).toBe('0');
    expect(readUserNavCollapsed(storage)).toBe(false);

    const broken = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      }
    };
    expect(readUserNavCollapsed(broken)).toBe(false);
    expect(() => writeUserNavCollapsed(true, broken)).not.toThrow();

    expect(readUserNavCollapsed(null)).toBe(false);
    expect(readUserNavCollapsed(undefined)).toBe(false);
    expect(() => writeUserNavCollapsed(true, null)).not.toThrow();
    expect(() => writeUserNavCollapsed(true, undefined)).not.toThrow();
  });
});

describe('UserShell sidebar collapse', () => {
  const shell = readFileSync('src/lib/user/components/UserShell.svelte', 'utf8');

  test('punya tombol toggle desktop dengan aria, ikon panel, dan transisi aman', () => {
    expect(shell).toContain('PanelLeftClose');
    expect(shell).toContain('PanelLeftOpen');
    expect(shell).toContain('data-nav-toggle');
    expect(shell).toContain('aria-label={toggleLabel}');
    expect(shell).toContain('aria-expanded={!collapsed}');
    expect(shell).toContain('aria-controls="user-desktop-nav"');
    expect(shell).toContain('title={toggleLabel}');
    expect(shell).toContain('userNavAsideWidthClass(');
    expect(shell).toContain('lg:transition-[width]');
    expect(shell).toContain('motion-reduce:transition-none');
    expect(shell).toContain('userNavToggleLabel(collapsed)');
  });

  test('memakai localStorage helper, data-surface dark, dan label sr-only saat ciut', () => {
    expect(shell).toContain('readUserNavCollapsed(browserStorage())');
    expect(shell).toContain('writeUserNavCollapsed(collapsed, browserStorage())');
    expect(shell).toContain('data-surface="dark"');
    expect(shell).toContain("compact ? 'sr-only' : undefined");
    expect(shell).toContain("title={compact ? item.label : undefined}");
    expect(shell).toContain('{@render navLinks(false, collapsed)}');
    expect(shell).toContain('{@render userSummary(collapsed)}');
    expect(shell).toContain("collapsed ? 'flex-col items-center px-3' : 'items-center justify-between px-5'");
    expect(shell).toContain("collapsed ? 'Keluar' : undefined");
  });

  test('perilaku mobile tetap: menu, Escape, dan tutup saat pindah rute', () => {
    expect(shell).toContain('let mobileOpen = $state(false)');
    expect(shell).toContain("event.key === 'Escape' && mobileOpen");
    expect(shell).toContain('closeMobile(true)');
    expect(shell).toContain('mobileOpen = false;');
    expect(shell).toContain('aria-controls="user-mobile-nav"');
    expect(shell).toContain('id="user-mobile-nav"');
    expect(shell).toContain('{@render navLinks(true)}');
    expect(shell).not.toContain('\u2014');
  });
});
