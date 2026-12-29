import { SITE_URL } from '#lib/public/catalog-helpers.ts';
import { FAQ_CONTENT } from '#lib/public/landing-content.ts';

export const ORGANIZATION_ID = `${SITE_URL}/#organization`;
export const WEBSITE_ID = `${SITE_URL}/#website`;
export const LANDING_FAQ_ID = `${SITE_URL}/#faq`;
export const ORGANIZATION_LOGO_URL = `${SITE_URL}/brand/mahasigma-mark-512.png`;
export const ORGANIZATION_DESCRIPTION =
  'Platform belajar dan tryout online untuk persiapan SNBT-UTBK siswa SMA di Indonesia.';

export interface OrganizationNode {
  '@type': 'Organization';
  '@id': string;
  name: string;
  url: string;
  logo: string;
  description: string;
}

export interface WebSiteNode {
  '@type': 'WebSite';
  '@id': string;
  name: string;
  url: string;
  inLanguage: string;
  publisher: { '@id': string };
}

export interface QuestionNode {
  '@type': 'Question';
  name: string;
  acceptedAnswer: { '@type': 'Answer'; text: string };
}

export interface FaqPageNode {
  '@type': 'FAQPage';
  '@id': string;
  mainEntity: QuestionNode[];
}

export interface LandingStructuredData {
  '@context': 'https://schema.org';
  '@graph': [OrganizationNode, WebSiteNode, FaqPageNode];
}

/**
 * JSON-LD landing: identitas Organization + WebSite, ditambah FAQPage yang
 * pertanyaan dan jawabannya diambil langsung dari FAQ_CONTENT agar sama persis
 * dengan yang tampil di halaman. Tidak memuat sameAs atau kontak yang belum ada.
 */
export function buildLandingJsonLd(): LandingStructuredData {
  return {
    '@context': 'https://schema.org',
    '@graph': [
      {
        '@type': 'Organization',
        '@id': ORGANIZATION_ID,
        name: 'Mahasigma',
        url: SITE_URL,
        logo: ORGANIZATION_LOGO_URL,
        description: ORGANIZATION_DESCRIPTION
      },
      {
        '@type': 'WebSite',
        '@id': WEBSITE_ID,
        name: 'Mahasigma',
        url: SITE_URL,
        inLanguage: 'id-ID',
        publisher: { '@id': ORGANIZATION_ID }
      },
      {
        '@type': 'FAQPage',
        '@id': LANDING_FAQ_ID,
        mainEntity: FAQ_CONTENT.items.map((item) => ({
          '@type': 'Question',
          name: item.question,
          acceptedAnswer: {
            '@type': 'Answer',
            text: item.answer
          }
        }))
      }
    ]
  };
}

/**
 * Serialisasi JSON-LD untuk disisipkan ke dalam <script type="application/ld+json">.
 * `<`, `>`, `&`, dan pemisah baris Unicode di-escape menjadi urutan `\uXXXX`
 * yang tetap JSON valid, sehingga isi data tidak dapat menutup tag script.
 */
export function serializeJsonLd(data: unknown): string {
  const json = JSON.stringify(data) ?? 'null';
  return json
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/&/g, '\\u0026')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029');
}
