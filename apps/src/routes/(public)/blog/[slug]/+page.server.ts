import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { getBlogPost } from '#lib/api/endpoints/public.ts';
import { extractPlainTextExcerpt, isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const slug = params.slug.trim();
  if (!slug) {
    error(404, 'Artikel tidak ditemukan');
  }

  try {
    const post = await getBlogPost(slug, apiServer(fetch));
    const excerpt =
      post.excerpt?.trim() ||
      extractPlainTextExcerpt(
        post.content,
        160,
        `Baca artikel ${post.title} di blog Mahasigma.`
      );

    return { post, excerpt };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Artikel tidak ditemukan');
    }
    throw err;
  }
};
