import { describe, expect, mock, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// Stub modul env virtual SvelteKit agar apiServer + route sitemap bisa diuji
// dengan fetch tiruan tanpa jaringan dan tanpa build SvelteKit.
mock.module('#lib/api/env.ts', () => ({
  API_BASE_URL: 'https://api.mahasigma.cloud',
  DEFAULT_API_BASE_URL: 'https://api.mahasigma.cloud'
}));

const { apiServer } = await import('#lib/api/client.ts');
const { GET } = await import('../src/routes/sitemap.xml/+server.ts');
const { STATIC_SITEMAP_PATHS, buildSitemapXml, collectSitemapPaths, escapeXml } = await import(
  '#lib/public/sitemap.ts'
);

type MockHandler = (url: URL) => Response | Promise<Response>;

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' }
  });
}

function page<T>(data: T[]) {
  return {
    data,
    meta: { page: 1, per_page: 100, total: data.length, total_pages: 1 }
  };
}

function createMockFetch(overrides: Record<string, MockHandler> = {}) {
  const calls: string[] = [];
  const routes: Record<string, MockHandler> = {
    '/v1/blog': () =>
      jsonResponse(
        page([
          { slug: 'strategi-belajar-snbt' },
          { slug: 'tips-tryout' },
          { slug: 'strategi-belajar-snbt' }
        ])
      ),
    '/v1/shop/packages': () =>
      jsonResponse(page([{ slug: 'paket-intensif' }, { slug: 'paket-gratis' }])),
    '/v1/kampus': () =>
      jsonResponse(page([{ slug: 'universitas-indonesia' }, { slug: 'itb' }])),
    '/v1/reviews': () =>
      jsonResponse(page([{ id: 53 }, { id: 7 }, { id: 0 }, { id: 'x' }])),
    '/v1/lessons/categories': () =>
      jsonResponse({ data: [{ slug: 'snbt' }, { slug: 'tka' }, { slug: 'snbt' }] }),
    '/v1/lessons/categories/snbt/subtests': () =>
      jsonResponse({ data: [{ slug: 'penalaran-umum' }, { slug: 'penalaran-umum' }] }),
    '/v1/lessons/categories/tka/subtests': () =>
      jsonResponse({ data: [{ slug: 'matematika' }] }),
    '/v1/lessons/snbt/penalaran-umum/chapters': () =>
      jsonResponse({ data: [{ slug: 'bab-1' }, { slug: 'bab-2' }] }),
    '/v1/lessons/tka/matematika/chapters': () =>
      jsonResponse({ data: [{ slug: 'aljabar' }] }),
    ...overrides
  };

  const fetchFn = async (input: string, _init?: RequestInit): Promise<Response> => {
    calls.push(input);
    const url = new URL(input);
    const handler = routes[url.pathname];
    if (handler) return handler(url);
    return jsonResponse({ error: { code: 'NOT_FOUND', message: 'not found' } }, 404);
  };

  return { fetchFn, calls };
}

function extractLocs(xml: string): string[] {
  return [...xml.matchAll(/<loc>([\s\S]*?)<\/loc>/g)].map((match) => match[1] ?? '');
}

describe('sitemap XML builder', () => {
  test('escapeXml meng-escape karakter khusus XML', () => {
    expect(escapeXml(`<a href="x">Tom & Jerry's</a>`)).toBe(
      '&lt;a href=&quot;x&quot;&gt;Tom &amp; Jerry&apos;s&lt;/a&gt;'
    );
  });

  test('menghasilkan XML valid, dedupe, urutan stabil, dan escape karakter khusus', () => {
    const xml = buildSitemapXml([
      '/',
      '/about',
      '/about',
      'https://mahasigma.cloud/about',
      '/blog/a?x=1&y=<z>',
      '   '
    ]);

    expect(xml.startsWith('<?xml version="1.0" encoding="UTF-8"?>\n')).toBe(true);
    expect(xml).toContain('<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">');
    expect(xml.endsWith('</urlset>\n')).toBe(true);
    expect(extractLocs(xml)).toEqual([
      'https://mahasigma.cloud/',
      'https://mahasigma.cloud/about',
      'https://mahasigma.cloud/blog/a?x=1&amp;y=&lt;z&gt;'
    ]);
    expect(xml.match(/https:\/\/mahasigma\.cloud\/about/g)?.length).toBe(1);
  });

  test('daftar kosong tetap menghasilkan urlset valid', () => {
    expect(buildSitemapXml([])).toBe(
      '<?xml version="1.0" encoding="UTF-8"?>\n' +
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n' +
        '</urlset>\n'
    );
  });
});

describe('collectSitemapPaths', () => {
  test('menggabungkan route statis dan URL dinamis dari API, dedupe, urutan stabil', async () => {
    const { fetchFn, calls } = createMockFetch();
    const paths = await collectSitemapPaths(apiServer(fetchFn));

    expect(paths.slice(0, STATIC_SITEMAP_PATHS.length)).toEqual([...STATIC_SITEMAP_PATHS]);
    const dynamic = paths.slice(STATIC_SITEMAP_PATHS.length);
    expect(dynamic).toEqual([...dynamic].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)));
    expect(new Set(paths).size).toBe(paths.length);

    for (const expected of [
      '/blog/strategi-belajar-snbt',
      '/blog/tips-tryout',
      '/shop/paket-intensif',
      '/shop/paket-gratis',
      '/kampus/universitas-indonesia',
      '/kampus/itb',
      '/reviews/53',
      '/reviews/7',
      '/lessons/snbt',
      '/lessons/tka',
      '/lessons/snbt/penalaran-umum',
      '/lessons/tka/matematika',
      '/lessons/snbt/penalaran-umum/bab-1',
      '/lessons/snbt/penalaran-umum/bab-2',
      '/lessons/tka/matematika/aljabar'
    ]) {
      expect(paths).toContain(expected);
    }

    // ID review tidak valid dan duplikat slug tidak ikut masuk.
    expect(paths).not.toContain('/reviews/0');
    expect(paths).not.toContain('/reviews/x');
    expect(paths.filter((path) => path === '/blog/strategi-belajar-snbt')).toHaveLength(1);
    expect(paths.filter((path) => path === '/lessons/snbt')).toHaveLength(1);

    // Area login/user/admin tidak boleh masuk sitemap.
    expect(
      paths.some((path) => /^\/(login|register|dashboard|tryout|admin|transaksi|profil)(\/|$)/.test(path))
    ).toBe(false);

    // Daftar paginasi dibatasi satu halaman per_page=100, tanpa loop pagination.
    const listCalls = calls.filter((input) =>
      /\/v1\/(blog|shop\/packages|kampus|reviews)(\?|$)/.test(input)
    );
    expect(listCalls).toHaveLength(4);
    for (const call of listCalls) {
      const url = new URL(call);
      expect(url.searchParams.get('page')).toBe('1');
      expect(url.searchParams.get('per_page')).toBe('100');
    }
  });
});

describe('GET /sitemap.xml', () => {
  test('mengembalikan 200 XML dengan header yang benar dan URL statis + dinamis', async () => {
    const { fetchFn } = createMockFetch();
    const response = await GET({ fetch: fetchFn } as never);

    expect(response.status).toBe(200);
    expect(response.headers.get('Content-Type')).toBe('application/xml; charset=utf-8');
    expect(response.headers.get('Cache-Control')).toBe('public, max-age=3600');

    const xml = await response.text();
    expect(xml.startsWith('<?xml version="1.0" encoding="UTF-8"?>')).toBe(true);
    expect(xml).toContain('<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">');

    const locs = extractLocs(xml);
    expect(new Set(locs).size).toBe(locs.length);
    for (const path of [
      '/',
      '/about',
      '/lessons',
      '/kampus',
      '/shop',
      '/blog',
      '/reviews',
      '/blog/strategi-belajar-snbt',
      '/shop/paket-intensif',
      '/kampus/universitas-indonesia',
      '/reviews/53',
      '/lessons/snbt',
      '/lessons/snbt/penalaran-umum',
      '/lessons/snbt/penalaran-umum/bab-2',
      '/lessons/tka/matematika/aljabar'
    ]) {
      expect(locs).toContain(`https://mahasigma.cloud${path}`);
    }
  });

  test('kegagalan sebagian sumber API di-skip, respons tetap 200 dengan URL statis', async () => {
    const { fetchFn } = createMockFetch({
      '/v1/blog': () => jsonResponse({ error: { code: 'INTERNAL_ERROR' } }, 500),
      '/v1/kampus': () => {
        throw new Error('network down');
      },
      '/v1/reviews': () => jsonResponse({ data: null }),
      '/v1/lessons/categories/snbt/subtests': () =>
        jsonResponse({ error: { code: 'INTERNAL_ERROR' } }, 500)
    });

    const response = await GET({ fetch: fetchFn } as never);
    expect(response.status).toBe(200);
    expect(response.headers.get('Content-Type')).toBe('application/xml; charset=utf-8');

    const xml = await response.text();
    const locs = extractLocs(xml);
    for (const staticPath of STATIC_SITEMAP_PATHS) {
      expect(locs).toContain(`https://mahasigma.cloud${staticPath}`);
    }
    expect(locs).toContain('https://mahasigma.cloud/shop/paket-intensif');
    expect(locs).toContain('https://mahasigma.cloud/lessons/snbt');
    expect(locs).toContain('https://mahasigma.cloud/lessons/tka/matematika/aljabar');
    expect(locs).not.toContain('https://mahasigma.cloud/blog/strategi-belajar-snbt');
    expect(locs).not.toContain('https://mahasigma.cloud/kampus/universitas-indonesia');
    expect(locs).not.toContain('https://mahasigma.cloud/lessons/snbt/penalaran-umum');
  });

  test('semua sumber API gagal tetap 200 dengan seluruh route statis', async () => {
    const failingFetch = async () =>
      jsonResponse({ error: { code: 'INTERNAL_ERROR', message: 'down' } }, 500);
    const response = await GET({ fetch: failingFetch } as never);

    expect(response.status).toBe(200);
    expect(response.headers.get('Content-Type')).toBe('application/xml; charset=utf-8');
    expect(response.headers.get('Cache-Control')).toBe('public, max-age=3600');

    const xml = await response.text();
    expect(extractLocs(xml)).toEqual(
      STATIC_SITEMAP_PATHS.map((path) => `https://mahasigma.cloud${path}`)
    );
  });
});

describe('robots.txt dan llms.txt', () => {
  const staticRoot = join(import.meta.dir, '..', 'static');

  test('robots.txt memuat aturan crawl, area user yang diblokir, dan sitemap', () => {
    const robots = readFileSync(join(staticRoot, 'robots.txt'), 'utf8');
    expect(robots.endsWith('\n')).toBe(true);
    const lines = robots.trimEnd().split(/\r?\n/);
    expect(lines[0]).toBe('User-agent: *');
    expect(lines).toContain('Allow: /');
    for (const path of ['/admin', '/dashboard', '/tryout', '/transaksi', '/profil']) {
      expect(lines).toContain(`Disallow: ${path}`);
    }
    expect(lines).not.toContain('Disallow: /');
    expect(lines).toContain('Sitemap: https://mahasigma.cloud/sitemap.xml');
  });

  test('llms.txt mengikuti format ringkas dan menautkan halaman publik utama', () => {
    const llms = readFileSync(join(staticRoot, 'llms.txt'), 'utf8');
    expect(llms.startsWith('# Mahasigma\n')).toBe(true);
    expect(llms).toContain('\n> ');
    expect(llms).toContain('## Halaman utama');
    expect(llms.endsWith('\n')).toBe(true);
    expect(llms).not.toContain('\u2014');

    for (const url of [
      'https://mahasigma.cloud/',
      'https://mahasigma.cloud/about',
      'https://mahasigma.cloud/blog',
      'https://mahasigma.cloud/lessons',
      'https://mahasigma.cloud/kampus',
      'https://mahasigma.cloud/shop',
      'https://mahasigma.cloud/reviews'
    ]) {
      expect(llms).toContain(`(${url})`);
    }

    expect(llms.toLowerCase()).toContain('login');
    expect(llms).toContain('memerlukan akun');
    expect(llms).not.toMatch(/@mahasigma|mailto:|telepon|whatsapp/i);
  });
});
