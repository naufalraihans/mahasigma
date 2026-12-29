import { describe, expect, mock, test } from 'bun:test';
import { buildGoogleStartUrl, GOOGLE_START_PATH } from '#lib/api/endpoints/auth.ts';
import {
  GOOGLE_AUTH_ERROR_FALLBACK,
  googleAuthErrorMessage
} from '#lib/auth/errors.ts';

const LOCAL_BASE = 'http://localhost:8080';
const PROD_BASE = 'https://api.mahasigma.cloud';

// Stub modul env (yang aslinya mengimpor modul virtual SvelteKit `$app/env/public`)
// supaya `googleStartUrl` bisa diuji dengan base URL lokal tanpa build SvelteKit.
mock.module('#lib/api/env.ts', () => ({
  API_BASE_URL: LOCAL_BASE
}));

const { googleStartUrl } = await import('#lib/api/google-oauth.ts');

describe('googleStartUrl', () => {
  test('default next /dashboard memakai PUBLIC_API_BASE_URL dari env (lokal)', () => {
    const url = googleStartUrl();
    expect(url).toBe(`${LOCAL_BASE}/v1/auth/google/start?next=%2Fdashboard`);
    expect(url.startsWith(PROD_BASE)).toBe(false);

    const parsed = new URL(url);
    expect(parsed.origin).toBe(LOCAL_BASE);
    expect(parsed.pathname).toBe(GOOGLE_START_PATH);
    expect(parsed.searchParams.get('next')).toBe('/dashboard');
  });

  test('next null/undefined/kosong fallback ke /dashboard', () => {
    for (const next of [undefined, null, '', '   ']) {
      const parsed = new URL(googleStartUrl(next));
      expect(parsed.searchParams.get('next')).toBe('/dashboard');
    }
  });

  test('next internal dibawa utuh dan ter-encode di query', () => {
    const internal = '/tryout/utbk/kerjakan?attempt=12#soal-3';
    const url = googleStartUrl(internal);
    expect(url.startsWith(`${LOCAL_BASE}/v1/auth/google/start?`)).toBe(true);
    expect(url).toContain(
      'next=%2Ftryout%2Futbk%2Fkerjakan%3Fattempt%3D12%23soal-3'
    );

    const parsed = new URL(url);
    expect(parsed.pathname).toBe('/v1/auth/google/start');
    expect(parsed.searchParams.get('next')).toBe(internal);
    expect(parsed.hash).toBe('');
    expect(parsed.searchParams.getAll('next')).toEqual([internal]);
  });

  test('next eksternal/tidak aman fallback ke /dashboard', () => {
    const unsafe = [
      'https://evil.example',
      'http://evil.example/login',
      '//evil.example',
      '/\\evil.example',
      '/path\\to',
      'javascript:alert(1)',
      'dashboard',
      ' /transaksi',
      '/foo\nbar',
      '/foo\tbar'
    ];
    for (const next of unsafe) {
      const parsed = new URL(googleStartUrl(next));
      expect(parsed.searchParams.get('next')).toBe('/dashboard');
      expect(parsed.origin).toBe(LOCAL_BASE);
    }
  });

  test('base lokal/produksi bisa diganti lewat argumen (termasuk trailing slash)', () => {
    expect(googleStartUrl('/transaksi', 'http://localhost:8080/')).toBe(
      `${LOCAL_BASE}/v1/auth/google/start?next=%2Ftransaksi`
    );
    expect(googleStartUrl('/transaksi', `${PROD_BASE}///`)).toBe(
      `${PROD_BASE}/v1/auth/google/start?next=%2Ftransaksi`
    );
    expect(googleStartUrl('https://evil.example', PROD_BASE)).toBe(
      `${PROD_BASE}/v1/auth/google/start?next=%2Fdashboard`
    );
  });

  test('buildGoogleStartUrl: base kosong/undefined fallback ke default aplikasi', () => {
    expect(buildGoogleStartUrl('', '/transaksi')).toBe(
      `${PROD_BASE}/v1/auth/google/start?next=%2Ftransaksi`
    );
    expect(buildGoogleStartUrl(undefined, null)).toBe(
      `${PROD_BASE}/v1/auth/google/start?next=%2Fdashboard`
    );
  });
});

describe('googleAuthErrorMessage', () => {
  const cases: Array<[string, string[]]> = [
    ['not_configured', ['belum tersedia']],
    ['denied', ['membatalkan']],
    ['state', ['kedaluwarsa']],
    ['oauth_failed', ['Gagal terhubung ke Google']],
    ['email_unverified', ['belum terverifikasi']],
    ['email_not_supported', ['email dan password', 'Gmail']],
    ['inactive', ['tidak aktif']]
  ];

  test('semua kode google_error dipetakan ke pesan Bahasa Indonesia yang ramah', () => {
    const messages = new Set<string>();
    for (const [code, fragments] of cases) {
      const message = googleAuthErrorMessage(code);
      expect(message.length).toBeGreaterThan(20);
      expect(message).not.toContain(code);
      for (const fragment of fragments) {
        expect(message).toContain(fragment);
      }
      messages.add(message);
    }
    expect(messages.size).toBe(cases.length);
  });

  test('email_not_supported menjelaskan opsi email/password atau akun Gmail', () => {
    const message = googleAuthErrorMessage('email_not_supported');
    expect(message).toContain('email dan password');
    expect(message).toContain('Gmail');
  });

  test('kode tidak dikenal/kosong/null fallback ke pesan umum (bukan kode mentah)', () => {
    for (const code of ['unknown_code', '', '   ', null, undefined]) {
      const message = googleAuthErrorMessage(code);
      expect(message).toBe(GOOGLE_AUTH_ERROR_FALLBACK);
      expect(message.length).toBeGreaterThan(20);
    }
    expect(googleAuthErrorMessage('some_raw_code')).not.toContain('some_raw_code');
  });

  test('normalisasi trim + lowercase untuk kode dari query', () => {
    expect(googleAuthErrorMessage('  DENIED  ')).toBe(googleAuthErrorMessage('denied'));
  });
});
