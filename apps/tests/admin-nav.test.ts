import { describe, expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { ADMIN_NAV_ITEMS, adminNavKey } from '#lib/admin/nav.ts';

describe('navigasi admin yang sudah diimplementasikan', () => {
  test('menautkan sebelas halaman nyata tanpa dead link dan tanpa bank soal global', () => {
    expect(ADMIN_NAV_ITEMS).toHaveLength(11);
    expect(new Set(ADMIN_NAV_ITEMS.map((item) => item.href)).size).toBe(11);
    const hrefs: string[] = ADMIN_NAV_ITEMS.map((item) => item.href);
    const keys: string[] = ADMIN_NAV_ITEMS.map((item) => item.key);
    expect(hrefs).not.toContain('/admin/questions');
    expect(keys).not.toContain('questions');
    expect(ADMIN_NAV_ITEMS.some((item) => /bank soal/i.test(item.label))).toBe(false);
    for (const item of ADMIN_NAV_ITEMS) {
      expect(existsSync(`src/routes/(admin)${item.href}/+page.svelte`)).toBe(true);
      expect(existsSync(`src/routes/(admin)${item.href}/+page.ts`)).toBe(true);
    }
    expect(existsSync('src/routes/(admin)/admin/tryouts/[id]/+page.svelte')).toBe(true);
    expect(existsSync('src/routes/(admin)/admin/tryouts/[id]/+page.ts')).toBe(true);
  });

  test('path bank soal lama dialihkan ke daftar tryout', () => {
    const legacyLoad = readFileSync('src/routes/(admin)/admin/questions/+page.ts', 'utf8');
    const legacyPage = readFileSync('src/routes/(admin)/admin/questions/+page.svelte', 'utf8');
    expect(legacyLoad).toContain("redirect(307, '/admin/tryouts')");
    expect(legacyLoad).not.toContain('listAdminQuestions');
    expect(legacyPage).not.toMatch(/Bank soal/i);
  });

  test('menentukan item aktif berdasarkan batas segmen, termasuk rute detail tryout', () => {
    expect(adminNavKey('/admin')).toBe('dashboard');
    expect(adminNavKey('/admin/')).toBe('dashboard');
    for (const item of ADMIN_NAV_ITEMS.filter((item) => item.key !== 'dashboard')) {
      expect(adminNavKey(item.href)).toBe(item.key);
      expect(adminNavKey(`${item.href}/12`)).toBe(item.key);
    }
    expect(adminNavKey('/admin/tryouts')).toBe('tryouts');
    expect(adminNavKey('/admin/tryouts/12')).toBe('tryouts');
    expect(adminNavKey('/admin/tryouts/12/')).toBe('tryouts');
    expect(adminNavKey('/admin/questions')).toBeNull();
    expect(adminNavKey('/admin/questions/12')).toBeNull();
    expect(adminNavKey('/admin/users-unknown')).toBeNull();
    expect(adminNavKey('/admin/lessons')).toBe('lessons');
    expect(adminNavKey('/admin/lessons/12')).toBe('lessons');
    expect(adminNavKey('/admin/blog')).toBe('blog');
    expect(adminNavKey('/admin/blog/12')).toBe('blog');
    expect(adminNavKey('/admin/tools/pdf')).toBe('pdf-tools');
    expect(adminNavKey('/admin/tools/pdf/')).toBe('pdf-tools');
    expect(adminNavKey('/admin/tools/pdf/job-12')).toBe('pdf-tools');
    expect(adminNavKey('/admin/tools')).toBeNull();
    expect(adminNavKey('/admin/tools/pdf-unknown')).toBeNull();
    expect(adminNavKey('/dashboard')).toBeNull();
  });
});
