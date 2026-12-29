import type { RequestHandler } from './$types';
import { apiServer } from '#lib/api/client.ts';
import {
  STATIC_SITEMAP_PATHS,
  buildSitemapXml,
  collectSitemapPaths
} from '#lib/public/sitemap.ts';

// Dibangun saat request agar URL dinamis mengikuti data API terbaru.
export const prerender = false;

export const GET: RequestHandler = async ({ fetch }) => {
  let paths: string[];
  try {
    paths = await collectSitemapPaths(apiServer(fetch));
  } catch {
    // Collector sudah menangani kegagalan per sumber; fallback ini menjaga sitemap tetap 200.
    paths = [...STATIC_SITEMAP_PATHS];
  }

  const xml = buildSitemapXml(paths);
  return new Response(xml, {
    status: 200,
    headers: {
      'Content-Type': 'application/xml; charset=utf-8',
      'Cache-Control': 'public, max-age=3600'
    }
  });
};
