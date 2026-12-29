import { goto } from '$app/navigation';

export type AuthNavigateOptions = {
  replace?: boolean;
};

/** SvelteKit 3 melempar error ini saat `goto` menuju URL yang belum punya route di app. */
export function isRouteMissingError(error: unknown): boolean {
  return error instanceof Error && /navigation_route_missing/.test(error.message);
}

/**
 * Navigasi internal untuk transisi auth. `goto` SvelteKit 3 menolak URL tanpa route;
 * selama halaman tujuan belum tersedia (mis. /dashboard belum diimplementasikan), fallback
 * ke navigasi dokumen penuh agar URL tujuan tetap tercapai dan guard cookie server tetap jalan.
 */
export async function navigateAfterAuth(
  target: string,
  options: AuthNavigateOptions = {}
): Promise<void> {
  try {
    await goto(target, { replace: options.replace });
  } catch (error) {
    if (!isRouteMissingError(error)) throw error;
    if (typeof window === 'undefined') throw error;
    if (options.replace) window.location.replace(target);
    else window.location.assign(target);
  }
}
