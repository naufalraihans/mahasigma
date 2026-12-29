/** Key localStorage untuk state ciut/buka sidebar navigasi user. */
export const USER_NAV_COLLAPSED_STORAGE_KEY = 'mahasigma:user-nav-collapsed';

export const USER_NAV_ASIDE_WIDTH = {
  expanded: 'lg:w-64',
  collapsed: 'lg:w-20'
} as const;

export type NavStorageReader = { getItem(key: string): string | null };
export type NavStorageWriter = { setItem(key: string, value: string): void };

/** Kelas lebar sidebar desktop sesuai state ciut. */
export function userNavAsideWidthClass(collapsed: boolean): string {
  return collapsed ? USER_NAV_ASIDE_WIDTH.collapsed : USER_NAV_ASIDE_WIDTH.expanded;
}

/** Label aksesibel + tooltip untuk tombol toggle sidebar desktop. */
export function userNavToggleLabel(collapsed: boolean): string {
  return collapsed ? 'Buka navigasi' : 'Ciutkan navigasi';
}

/** Baca state ciut dari localStorage; aman bila storage tidak tersedia atau diblokir. */
export function readUserNavCollapsed(storage: NavStorageReader | null | undefined): boolean {
  if (!storage) return false;
  try {
    return storage.getItem(USER_NAV_COLLAPSED_STORAGE_KEY) === '1';
  } catch {
    return false;
  }
}

/** Simpan state ciut ke localStorage; kegagalan storage diabaikan. */
export function writeUserNavCollapsed(
  collapsed: boolean,
  storage: NavStorageWriter | null | undefined
): void {
  if (!storage) return;
  try {
    storage.setItem(USER_NAV_COLLAPSED_STORAGE_KEY, collapsed ? '1' : '0');
  } catch {
    // Mode privat atau kuota penuh: state tetap berlaku selama sesi.
  }
}
