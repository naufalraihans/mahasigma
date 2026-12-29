import { describe, expect, test } from 'bun:test';
import {
  PUBLIC_NAV_CTA,
  PUBLIC_NAV_LEFT_LINKS,
  PUBLIC_NAV_LINKS,
  PUBLIC_NAV_LOGIN,
  PUBLIC_NAV_REGISTER,
  PUBLIC_NAV_RIGHT_LINKS,
  isNavLinkActive,
  withHomeBreadcrumb
} from '#lib/public/nav-links.ts';

describe('navigasi publik', () => {
  test('semua link header memakai route public nyata dan bukan href="#"', () => {
    const all = [...PUBLIC_NAV_LINKS, PUBLIC_NAV_CTA, PUBLIC_NAV_LOGIN, PUBLIC_NAV_REGISTER];
    expect(all.map((link) => link.href)).toEqual([
      '/',
      '/lessons',
      '/kampus',
      '/blog',
      '/reviews',
      '/about',
      '/shop',
      '/login',
      '/register'
    ]);
    expect(all.every((link) => link.href.startsWith('/') && link.href !== '#')).toBe(true);
    expect(new Set(all.map((link) => link.href)).size).toBe(all.length);
  });

  test('grup kiri dan kanan mengapit logo dengan CTA di kanan', () => {
    expect(PUBLIC_NAV_LEFT_LINKS.map((link) => link.href)).toEqual([
      '/',
      '/lessons',
      '/kampus',
      '/blog'
    ]);
    expect(PUBLIC_NAV_RIGHT_LINKS.map((link) => link.href)).toEqual(['/reviews', '/about']);
    expect([...PUBLIC_NAV_LEFT_LINKS, ...PUBLIC_NAV_RIGHT_LINKS]).toEqual([...PUBLIC_NAV_LINKS]);
    expect(PUBLIC_NAV_CTA).toEqual({ label: 'Paket Tryout', href: '/shop' });
  });

  test('aksi auth tersedia terpisah dari daftar nav utama', () => {
    expect(PUBLIC_NAV_LOGIN).toEqual({ label: 'Masuk', href: '/login' });
    expect(PUBLIC_NAV_REGISTER).toEqual({ label: 'Daftar', href: '/register' });
    const navHrefs = [...PUBLIC_NAV_LINKS, PUBLIC_NAV_CTA].map((link) => link.href);
    expect(navHrefs).not.toContain(PUBLIC_NAV_LOGIN.href);
    expect(navHrefs).not.toContain(PUBLIC_NAV_REGISTER.href);
  });
});

describe('isNavLinkActive', () => {
  test('Beranda hanya aktif di root', () => {
    expect(isNavLinkActive('/', '/')).toBe(true);
    expect(isNavLinkActive('/lessons', '/')).toBe(false);
    expect(isNavLinkActive('/kampus/universitas-contoh-nusantara', '/')).toBe(false);
  });

  test('link aktif pada halaman sendiri dan turunannya', () => {
    expect(isNavLinkActive('/lessons', '/lessons')).toBe(true);
    expect(isNavLinkActive('/lessons/persiapan-snbt', '/lessons')).toBe(true);
    expect(isNavLinkActive('/kampus/universitas-contoh-nusantara', '/kampus')).toBe(true);
    expect(isNavLinkActive('/blog/strategi-belajar-snbt', '/blog')).toBe(true);
    expect(isNavLinkActive('/reviews/1', '/reviews')).toBe(true);
    expect(isNavLinkActive('/shop/paket-intensif-snbt', '/shop')).toBe(true);
    expect(isNavLinkActive('/about', '/about')).toBe(true);
    expect(isNavLinkActive('/login', '/login')).toBe(true);
    expect(isNavLinkActive('/register', '/register')).toBe(true);
    expect(isNavLinkActive('/login', '/register')).toBe(false);
  });

  test('tidak salah cocok dengan prefix mirip', () => {
    expect(isNavLinkActive('/blogger', '/blog')).toBe(false);
    expect(isNavLinkActive('/about-us', '/about')).toBe(false);
    expect(isNavLinkActive('/shopee', '/shop')).toBe(false);
    expect(isNavLinkActive('/about', '/shop')).toBe(false);
    expect(isNavLinkActive('/login-lain', '/login')).toBe(false);
    expect(isNavLinkActive('', '/')).toBe(true);
  });
});

describe('withHomeBreadcrumb', () => {
  test('mengawali breadcrumb dengan Beranda → "/"', () => {
    expect(withHomeBreadcrumb([{ label: 'Paket Tryout' }])).toEqual([
      { label: 'Beranda', href: '/' },
      { label: 'Paket Tryout' }
    ]);
    expect(
      withHomeBreadcrumb([{ label: 'Kampus', href: '/kampus' }, { label: 'Universitas Contoh' }])
    ).toEqual([
      { label: 'Beranda', href: '/' },
      { label: 'Kampus', href: '/kampus' },
      { label: 'Universitas Contoh' }
    ]);
  });

  test('tidak menggandakan Beranda dan tetap kosong untuk input kosong', () => {
    const existing = [
      { label: 'Beranda', href: '/' },
      { label: 'Kampus', href: '/kampus' },
      { label: 'Universitas Contoh' }
    ];
    expect(withHomeBreadcrumb(existing)).toEqual(existing);
    expect(withHomeBreadcrumb([])).toEqual([]);
  });
});
