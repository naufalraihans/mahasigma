export interface FooterLink {
  label: string;
  href: string;
}

export interface FooterGroup {
  title: string;
  links: readonly FooterLink[];
}

/**
 * Tiga grup x lima tautan sesuai pemetaan footer di sitemap.md.
 * Ikon sosial sengaja tidak dirender sampai URL resmi tersedia.
 */
export const FOOTER_GROUPS: readonly FooterGroup[] = [
  {
    title: 'Belajar',
    links: [
      { label: 'Paket Tryout', href: '/shop' },
      { label: 'Materi Belajar', href: '/lessons' },
      { label: 'Kampus', href: '/kampus' },
      { label: 'Blog', href: '/blog' },
      { label: 'Testimoni', href: '/reviews' }
    ]
  },
  {
    title: 'Tentang',
    links: [
      { label: 'Tentang Kami', href: '/about' },
      { label: 'Kampus', href: '/kampus' },
      { label: 'Blog', href: '/blog' },
      { label: 'Testimoni', href: '/reviews' },
      { label: 'Paket Tryout', href: '/shop' }
    ]
  },
  {
    title: 'Bantuan',
    links: [
      { label: 'Masuk', href: '/login' },
      { label: 'Daftar', href: '/register' },
      { label: 'Profil', href: '/profil' },
      { label: 'Transaksi', href: '/transaksi' },
      { label: 'Lupa Password', href: '/forget-password' }
    ]
  }
];

export const FOOTER_BOTTOM_LINKS: readonly FooterLink[] = [
  { label: 'Kebijakan Privasi', href: '/about#privasi' },
  { label: 'Syarat & Ketentuan', href: '/about#ketentuan' },
  { label: 'Cookie', href: '/about#cookie' }
];
