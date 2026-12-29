export type UserNavKey = 'dashboard' | 'tryout' | 'transaksi' | 'profil';

export type UserNavItem = {
  key: UserNavKey;
  label: string;
  href: string;
};

export const USER_NAV_ITEMS: readonly UserNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: '/dashboard' },
  { key: 'tryout', label: 'Tryout', href: '/tryout' },
  { key: 'transaksi', label: 'Transaksi', href: '/transaksi' },
  { key: 'profil', label: 'Profil', href: '/profil' }
];

/** Tentukan item navigasi aktif dari pathname; route tak dikenal mengembalikan null. */
export function userNavKey(pathname: string): UserNavKey | null {
  for (const item of USER_NAV_ITEMS) {
    if (pathname === item.href || pathname.startsWith(`${item.href}/`)) return item.key;
  }
  return null;
}
