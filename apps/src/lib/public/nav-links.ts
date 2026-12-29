export interface PublicNavLink {
  label: string;
  href: string;
}

export interface BreadcrumbCrumb {
  label: string;
  href?: string;
}

/** Link navigasi utama public; semuanya mengarah ke route public yang tersedia. */
export const PUBLIC_NAV_LINKS: readonly PublicNavLink[] = [
  { label: 'Beranda', href: '/' },
  { label: 'Materi', href: '/lessons' },
  { label: 'Kampus', href: '/kampus' },
  { label: 'Blog', href: '/blog' },
  { label: 'Testimoni', href: '/reviews' },
  { label: 'Tentang', href: '/about' }
];

/** CTA kanan header menuju katalog paket. */
export const PUBLIC_NAV_CTA: PublicNavLink = { label: 'Paket Tryout', href: '/shop' };

/** Aksi autentikasi di header publik (desktop & panel seluler). */
export const PUBLIC_NAV_LOGIN: PublicNavLink = { label: 'Masuk', href: '/login' };
export const PUBLIC_NAV_REGISTER: PublicNavLink = { label: 'Daftar', href: '/register' };

/** Empat link kiri dan dua link kanan mengapit logo yang tetap di tengah. */
export const PUBLIC_NAV_LEFT_LINKS: readonly PublicNavLink[] = PUBLIC_NAV_LINKS.slice(0, 4);
export const PUBLIC_NAV_RIGHT_LINKS: readonly PublicNavLink[] = PUBLIC_NAV_LINKS.slice(4);

/** True bila pathname persis link atau berada di bawah segmen link tersebut. */
export function isNavLinkActive(pathname: string, href: string): boolean {
  const path = pathname || '/';
  if (href === '/') return path === '/';
  return path === href || path.startsWith(`${href}/`);
}

/** Pastikan setiap breadcrumb halaman public diawali "Beranda" → "/". */
export function withHomeBreadcrumb(items: readonly BreadcrumbCrumb[]): BreadcrumbCrumb[] {
  if (items.length === 0) return [];
  const first = items[0];
  if (first?.label === 'Beranda' && first?.href === '/') return [...items];
  return [{ label: 'Beranda', href: '/' }, ...items];
}
