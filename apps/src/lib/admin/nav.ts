/** Hanya route admin yang sudah diimplementasikan. */
export const ADMIN_NAV_ITEMS = [
  { href: '/admin', label: 'Ringkasan', key: 'dashboard' },
  { href: '/admin/users', label: 'Pengguna', key: 'users' },
  { href: '/admin/orders', label: 'Pesanan', key: 'orders' },
  { href: '/admin/entitlements', label: 'Akses paket', key: 'entitlements' },
  { href: '/admin/kampus', label: 'Kampus', key: 'kampus' },
  { href: '/admin/reviews', label: 'Ulasan', key: 'reviews' },
  { href: '/admin/tryouts', label: 'Tryout', key: 'tryouts' },
  { href: '/admin/packages', label: 'Paket', key: 'packages' },
  { href: '/admin/lessons', label: 'Lessons', key: 'lessons' },
  { href: '/admin/blog', label: 'Blog', key: 'blog' },
  { href: '/admin/tools/pdf', label: 'Alat PDF', key: 'pdf-tools' }
] as const;

export type AdminNavKey = (typeof ADMIN_NAV_ITEMS)[number]['key'];

export function adminNavKey(pathname: string): AdminNavKey | null {
  const normalized = pathname.replace(/\/+$/u, '') || '/';
  return ADMIN_NAV_ITEMS.find((item) =>
    normalized === item.href || (item.key !== 'dashboard' && normalized.startsWith(`${item.href}/`))
  )?.key ?? null;
}
