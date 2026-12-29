import { loadHasilData } from '#lib/user/attempt-page.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, url }) => loadHasilData(params.slug, url);
