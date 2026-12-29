import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/**
 * Bank soal global sudah tidak ada; soal selalu dikelola dari tryout pemiliknya.
 * Path lama dipertahankan sebagai pengalihan agar bookmark tidak berakhir 404.
 */
export const load: PageLoad = () => {
  redirect(307, '/admin/tryouts');
};
