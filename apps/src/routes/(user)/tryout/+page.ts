import { redirect } from '@sveltejs/kit';
import type { PageMeta } from '#lib/api/client.ts';
import { listAttempts } from '#lib/api/endpoints/tryout.ts';
import { listUserTryouts } from '#lib/api/endpoints/user.ts';
import { ApiError } from '#lib/api/errors.ts';
import { parsePagination } from '#lib/shared/pagination.ts';
import { loginHref } from '#lib/shared/validation/auth.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import { parseTryoutTab } from '#lib/user/tryout.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const tab = parseTryoutTab(url.searchParams.get('tab'));
  const { page, per_page } = parsePagination(url.searchParams);

  try {
    if (tab === 'riwayat') {
      const [tryoutsResponse, attemptsResponse] = await Promise.all([
        listUserTryouts(),
        listAttempts({ page, per_page })
      ]);
      const tryouts = Array.isArray(tryoutsResponse.data) ? tryoutsResponse.data : [];
      const attempts = Array.isArray(attemptsResponse.data) ? attemptsResponse.data : [];
      const meta: PageMeta = attemptsResponse.meta ?? {
        page,
        per_page,
        total: attempts.length,
        total_pages: attempts.length > 0 ? 1 : 0
      };
      return { tab, tryouts, attempts, meta, page, perPage: per_page };
    }

    const tryoutsResponse = await listUserTryouts();
    const tryouts = Array.isArray(tryoutsResponse.data) ? tryoutsResponse.data : [];
    const meta: PageMeta = { page: 1, per_page, total: 0, total_pages: 0 };
    return { tab, tryouts, attempts: [], meta, page: 1, perPage: per_page };
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      reset();
      redirect(307, loginHref({ next: `${url.pathname}${url.search}` }));
    }
    throw err;
  }
};
