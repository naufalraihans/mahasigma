import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { compile } from 'svelte/compiler';
import { render } from 'svelte/server';
import type { Component } from 'svelte';
import {
  COLLECTION_CONTENT,
  FAQ_CONTENT,
  HERO_CONTENT,
  LANDING_META,
  MATERIALS_CONTENT,
  WHY_MAHASIGMA_CONTENT
} from '#lib/public/landing-content.ts';
import {
  ORGANIZATION_LOGO_URL,
  buildLandingJsonLd,
  serializeJsonLd
} from '#lib/public/structured-data.ts';

const APP_ROOT = join(import.meta.dir, '..');

function readAppFile(relativePath: string): string {
  return readFileSync(join(APP_ROOT, relativePath), 'utf8');
}

function countWords(text: string): number {
  return text.trim().split(/\s+/).filter(Boolean).length;
}

describe('LANDING_META', () => {
  test('title 50-60 karakter, natural, memuat brand dan keyword utama', () => {
    const { title } = LANDING_META;
    expect(title).toBe('Mahasigma: Belajar Terarah, Tryout SNBT-UTBK & Materi UTBK');
    expect(title.length).toBeGreaterThanOrEqual(50);
    expect(title.length).toBeLessThanOrEqual(60);
    expect(title).toContain('Mahasigma');
    expect(title.toLowerCase()).toContain('belajar');
    expect(title.toLowerCase()).toContain('tryout');
    expect(title).toContain('SNBT-UTBK');
    expect(title).not.toContain('\u2014');
  });

  test('meta description 120-160 karakter, akurat, tanpa em dash', () => {
    const { description } = LANDING_META;
    expect(description).toBe(
      'Platform belajar dan tryout online persiapan SNBT-UTBK dengan tryout terukur, materi belajar terstruktur, analisis skor per subtest, dan info kampus.'
    );
    expect(description.length).toBeGreaterThanOrEqual(120);
    expect(description.length).toBeLessThanOrEqual(160);
    expect(description).toContain('SNBT-UTBK');
    expect(description).toContain('tryout');
    expect(description).toContain('info kampus');
    expect(description).not.toContain('\u2014');
  });

  test('canonical, gambar OG, dan alt tetap valid', () => {
    expect(LANDING_META.canonical).toBe('https://mahasigma.cloud/');
    expect(LANDING_META.image).toBe('/images/og-image.png');
    expect(LANDING_META.imageAlt.trim().length).toBeGreaterThan(0);
  });

  test('landing memakai LANDING_META, merender section baru dan JSON-LD dalam urutan benar', () => {
    const page = readAppFile('src/routes/(public)/+page.svelte');
    expect(page).toContain("import { LANDING_META } from '#lib/public/landing-content.ts';");
    expect(page).toContain('title={LANDING_META.title}');
    expect(page).toContain('description={LANDING_META.description}');
    expect(page).toContain("import JsonLd from '#lib/public/components/JsonLd.svelte';");
    expect(page).toContain('<JsonLd data={landingJsonLd} />');
    expect(page).toContain('<WhyMahasigma />');
    expect(page).toContain('<FaqSection />');

    const order = ['<MaterialsSection />', '<WhyMahasigma />', '<FaqSection />', '<NewsletterSection />'];
    const indices = order.map((token) => page.indexOf(token));
    expect(indices.every((index) => index >= 0)).toBe(true);
    expect([...indices].sort((a, b) => a - b)).toEqual(indices);
  });
});

describe('konten landing baru', () => {
  test('section Kenapa Mahasigma berisi 4-6 poin dengan judul dan deskripsi', () => {
    const items = WHY_MAHASIGMA_CONTENT.items;
    expect(items.length).toBeGreaterThanOrEqual(4);
    expect(items.length).toBeLessThanOrEqual(6);
    expect(new Set(items.map((item) => item.icon)).size).toBe(items.length);

    const whySource = readAppFile('src/lib/public/components/WhyMahasigma.svelte');
    expect(whySource).toContain('WHY_MAHASIGMA_CONTENT.items');
    expect(whySource).toContain('WHY_MAHASIGMA_CONTENT.closing');
    expect(WHY_MAHASIGMA_CONTENT.closing.trim().length).toBeGreaterThan(40);
    expect(WHY_MAHASIGMA_CONTENT.closing).not.toContain('\u2014');
    for (const item of items) {
      expect(item.title.trim().length).toBeGreaterThan(10);
      expect(item.description.trim().length).toBeGreaterThan(60);
      expect(`${item.title} ${item.description}`).not.toContain('\u2014');
      // Setiap ikon konten harus terdaftar di peta ikon komponen.
      expect(whySource).toContain(`${item.icon}:`);
    }
  });

  test('FAQ berisi 6-8 tanya-jawab, setiap jawaban 20-40 kata', () => {
    const items = FAQ_CONTENT.items;
    expect(items.length).toBeGreaterThanOrEqual(6);
    expect(items.length).toBeLessThanOrEqual(8);
    expect(new Set(items.map((item) => item.id)).size).toBe(items.length);

    for (const item of items) {
      expect(item.id.length).toBeGreaterThan(0);
      expect(item.question.endsWith('?')).toBe(true);
      const answerWords = countWords(item.answer);
      expect(answerWords).toBeGreaterThanOrEqual(20);
      expect(answerWords).toBeLessThanOrEqual(40);
      expect(`${item.question} ${item.answer}`).not.toContain('\u2014');
    }

    const faqSource = readAppFile('src/lib/public/components/FaqSection.svelte');
    expect(faqSource).toContain('FAQ_CONTENT.items');
    expect(faqSource).toContain('<details');
    expect(faqSource).toContain('<summary');
    expect(faqSource).toContain('{item.question}');
    expect(faqSource).toContain('{item.answer}');
    // Konten FAQ dirender langsung tanpa syarat tersembunyi sisi klien.
    expect(faqSource).not.toContain('{#if');
  });

  test('volume copy baru menambah substansi di atas baseline landing', () => {
    const whyWords = countWords(
      [
        WHY_MAHASIGMA_CONTENT.titleLead,
        WHY_MAHASIGMA_CONTENT.titleAccent,
        WHY_MAHASIGMA_CONTENT.description,
        WHY_MAHASIGMA_CONTENT.closing,
        ...WHY_MAHASIGMA_CONTENT.items.flatMap((item) => [item.title, item.description])
      ].join(' ')
    );
    const faqQuestionWords = countWords(
      [
        FAQ_CONTENT.titleLead,
        FAQ_CONTENT.titleAccent,
        FAQ_CONTENT.description,
        ...FAQ_CONTENT.items.map((item) => item.question)
      ].join(' ')
    );
    const faqAnswerWords = countWords(FAQ_CONTENT.items.map((item) => item.answer).join(' '));

    // Baseline audit landing sekitar 229 kata; copy baru di luar jawaban FAQ
    // (yang tetap ada di DOM meski <details> tertutup) sudah cukup membawa total lewat 500.
    expect(whyWords).toBeGreaterThanOrEqual(200);
    expect(faqAnswerWords).toBeGreaterThanOrEqual(200);
    expect(whyWords + faqQuestionWords).toBeGreaterThanOrEqual(275);
    expect(whyWords + faqQuestionWords + faqAnswerWords).toBeGreaterThanOrEqual(450);
  });
});

describe('alt gambar landing', () => {
  test('semua data gambar landing memiliki imageAlt non-kosong', () => {
    expect(HERO_CONTENT.imageAlt.trim().length).toBeGreaterThan(0);
    expect(COLLECTION_CONTENT.topics.every((topic) => topic.imageAlt.trim().length > 0)).toBe(true);
    expect(MATERIALS_CONTENT.items.every((item) => item.imageAlt.trim().length > 0)).toBe(true);
    expect(MATERIALS_CONTENT.items.map((item) => item.imageAlt)).toEqual([
      'Ilustrasi belajar terarah',
      'Ilustrasi belajar fleksibel',
      'Ilustrasi belajar bersama'
    ]);
  });

  test('komponen landing memakai alt bermakna, bukan alt kosong', () => {
    const productCard = readAppFile('src/lib/public/components/ProductCard.svelte');
    expect(productCard).toContain('alt={product.name}');
    expect(productCard).not.toContain('alt=""');

    const quickLook = readAppFile('src/lib/public/components/QuickLookModal.svelte');
    expect(quickLook).toContain('alt={product.name}');
    expect(quickLook).not.toContain('alt=""');

    const materials = readAppFile('src/lib/public/components/MaterialsSection.svelte');
    expect(materials).toContain('alt={item.imageAlt}');
    expect(materials).not.toContain('alt=""');

    const footer = readAppFile('src/lib/public/components/Footer.svelte');
    expect(footer).toContain('alt="Mahasigma"');
    expect(footer).not.toContain('alt=""');
  });

  test('setiap tag <img> di komponen landing memiliki atribut alt non-kosong', () => {
    const landingFiles = [
      'src/routes/(public)/+page.svelte',
      'src/routes/(public)/+layout.svelte',
      'src/lib/public/components/Header.svelte',
      'src/lib/public/components/Footer.svelte',
      'src/lib/public/components/HeroSection.svelte',
      'src/lib/public/components/FeaturedProducts.svelte',
      'src/lib/public/components/ProductCard.svelte',
      'src/lib/public/components/QuickLookModal.svelte',
      'src/lib/public/components/CollectionStrip.svelte',
      'src/lib/public/components/MaterialsSection.svelte',
      'src/lib/public/components/WhyMahasigma.svelte',
      'src/lib/public/components/FaqSection.svelte',
      'src/lib/public/components/NewsletterSection.svelte',
      'src/lib/shared/components/BrandMark.svelte'
    ];
    const imgTagPattern = /<img\b(?:"[^"]*"|'[^']*'|[^'">])*>/g;

    for (const file of landingFiles) {
      const source = readAppFile(file);
      const tags = source.match(imgTagPattern) ?? [];
      for (const tag of tags) {
        expect(tag).toContain('alt=');
        expect(tag).not.toMatch(/\balt=(?:""|''|\{\s*(?:''|""|``)\s*\})/);
      }
    }

    // Bukti langsung: tidak ada alt kosong tersisa di komponen landing.
    const componentsWithImages = landingFiles.filter((file) =>
      /<img\b|alt=/.test(readAppFile(file))
    );
    expect(componentsWithImages.length).toBeGreaterThan(0);
    for (const file of componentsWithImages) {
      expect(readAppFile(file)).not.toMatch(/\balt=(?:""|'')/);
    }
  });
});

describe('structured data JSON-LD', () => {
  test('builder menghasilkan Organization, WebSite, dan FAQPage yang sesuai konten', () => {
    const data = buildLandingJsonLd();
    expect(data['@context']).toBe('https://schema.org');
    expect(data['@graph'].map((node) => node['@type'])).toEqual([
      'Organization',
      'WebSite',
      'FAQPage'
    ]);

    const [organization, website, faqPage] = data['@graph'];
    expect(organization.name).toBe('Mahasigma');
    expect(organization.url).toBe('https://mahasigma.cloud');
    expect(organization.logo).toBe('https://mahasigma.cloud/brand/mahasigma-mark-512.png');
    expect(organization.logo).toBe(ORGANIZATION_LOGO_URL);
    expect(organization.description.length).toBeGreaterThan(20);
    expect('sameAs' in organization).toBe(false);
    expect('contactPoint' in organization).toBe(false);

    expect(website.name).toBe('Mahasigma');
    expect(website.url).toBe('https://mahasigma.cloud');
    expect(website.inLanguage).toBe('id-ID');
    expect(website.publisher).toEqual({ '@id': organization['@id'] });

    expect(faqPage.mainEntity).toHaveLength(FAQ_CONTENT.items.length);
    FAQ_CONTENT.items.forEach((item, index) => {
      expect(faqPage.mainEntity[index]).toEqual({
        '@type': 'Question',
        name: item.question,
        acceptedAnswer: { '@type': 'Answer', text: item.answer }
      });
    });
  });

  test('serializer menghasilkan JSON valid dan meng-escape karakter berbahaya', () => {
    const data = buildLandingJsonLd();
    const serialized = serializeJsonLd(data);
    expect(serialized).not.toContain('<');
    expect(JSON.parse(serialized)).toEqual(data);
    expect(serializeJsonLd({ x: '<' })).toBe('{"x":"\\u003c"}');

    const hostile = {
      '@context': 'https://schema.org',
      name: '</script><script>alert("xss")</script>',
      note: 'a & b > c \u2028 \u2029'
    };
    const escaped = serializeJsonLd(hostile);
    expect(escaped).not.toContain('<');
    expect(escaped).not.toContain('>');
    expect(escaped).not.toContain('&');
    expect(escaped).not.toMatch(/[\u2028\u2029]/);
    expect(escaped).toContain('\\u003c/script\\u003e');
    expect(JSON.parse(escaped)).toEqual(hostile);
  });

  async function renderJsonLdComponent(
    data: unknown
  ): Promise<{ head: string; body: string }> {
    const source = readAppFile('src/lib/public/components/JsonLd.svelte');
    const compiled = compile(source, { generate: 'server', filename: 'JsonLd.svelte' });
    const serverInternal = pathToFileURL(
      join(APP_ROOT, 'node_modules', 'svelte', 'src', 'internal', 'server', 'index.js')
    ).href;
    const structuredData = pathToFileURL(
      join(APP_ROOT, 'src', 'lib', 'public', 'structured-data.ts')
    ).href;
    const code = compiled.js.code
      .replace("'svelte/internal/server'", `'${serverInternal}'`)
      .replace("'#lib/public/structured-data.ts'", `'${structuredData}'`);
    const moduleUrl = `data:text/javascript;base64,${Buffer.from(code, 'utf8').toString('base64')}`;
    const mod = (await import(moduleUrl)) as {
      default: Component<{ data: unknown }>;
    };
    return render(mod.default, { props: { data } });
  }

  test('JsonLd.svelte SSR menyisipkan script JSON-LD valid di head', async () => {
    const data = buildLandingJsonLd();
    const { head } = await renderJsonLdComponent(data);
    const match = head.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/);
    expect(match).not.toBeNull();
    const json = match?.[1] ?? '';
    expect(json).not.toContain('<');
    expect(JSON.parse(json)).toEqual(data);
  });

  test('JsonLd.svelte SSR tidak bisa ditutup lebih awal oleh payload berbahaya', async () => {
    const hostile = {
      '@context': 'https://schema.org',
      name: '</script><script>alert(1)</script>'
    };
    const { head } = await renderJsonLdComponent(hostile);
    const openTag = '<script type="application/ld+json">';
    const start = head.indexOf(openTag);
    expect(start).toBeGreaterThanOrEqual(0);
    const contentStart = start + openTag.length;
    const end = head.indexOf('</script>', contentStart);
    expect(end).toBeGreaterThan(contentStart);
    const json = head.slice(contentStart, end);
    expect(json).not.toContain('<');
    expect(JSON.parse(json)).toEqual(hostile);
    expect(head.split('</script>').length - 1).toBe(1);
  });

  test('komponen JsonLd hanya merender script JSON-LD lewat svelte:head', () => {
    const source = readAppFile('src/lib/public/components/JsonLd.svelte');
    expect(source).toContain('<svelte:head>');
    expect(source).toContain('application/ld+json');
    expect(source).toContain('serializeJsonLd(data)');
  });
});
