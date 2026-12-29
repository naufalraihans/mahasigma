import { describe, expect, test } from 'bun:test';
import { GOOGLE_AUTH_ERROR_FALLBACK, googleAuthErrorMessage } from '#lib/auth/errors.ts';
import {
  forgetPasswordHref,
  loginHref,
  registerHref,
  safeNext,
  verifyEmailHref
} from '#lib/shared/validation/auth.ts';

describe('alur login: next konsisten dan tervalidasi', () => {
  test('forgetPasswordHref meneruskan email dan next aman', () => {
    expect(
      forgetPasswordHref({ email: 'budi@example.com', next: '/transaksi?order=7' })
    ).toBe('/forget-password?email=budi%40example.com&next=%2Ftransaksi%3Forder%3D7');
    expect(forgetPasswordHref({ next: '/profil' })).toBe('/forget-password?next=%2Fprofil');
  });

  test('forgetPasswordHref tanpa next tidak berubah (kompatibel dengan halaman lama)', () => {
    expect(forgetPasswordHref()).toBe('/forget-password');
    expect(forgetPasswordHref({ email: 'budi@example.com' })).toBe(
      '/forget-password?email=budi%40example.com'
    );
  });

  test('next eksternal/tidak aman tidak pernah diteruskan ke link auth', () => {
    const unsafe = ['https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)'];
    for (const next of unsafe) {
      expect(forgetPasswordHref({ next })).toBe('/forget-password');
      expect(loginHref({ next })).toBe('/login');
      expect(registerHref({ next })).toBe('/register');
      expect(verifyEmailHref({ next })).toBe('/verify-email');
      expect(safeNext(next)).toBe('/dashboard');
    }
  });

  test('next internal dipertahankan untuk semua tautan auth', () => {
    const next = '/transaksi?order=12';
    expect(loginHref({ next })).toBe('/login?next=%2Ftransaksi%3Forder%3D12');
    expect(registerHref({ next })).toBe('/register?next=%2Ftransaksi%3Forder%3D12');
    expect(verifyEmailHref({ next })).toBe('/verify-email?next=%2Ftransaksi%3Forder%3D12');
    expect(safeNext(next)).toBe(next);
    expect(safeNext('/edit?x=1')).toBe('/edit?x=1');
  });

  test('googleAuthErrorMessage tetap ramah untuk kode error Google dan fallback', () => {
    expect(googleAuthErrorMessage('not_configured')).toContain('belum tersedia');
    expect(googleAuthErrorMessage('denied')).toContain('membatalkan');
    expect(googleAuthErrorMessage('state')).toContain('kedaluwarsa');
    expect(googleAuthErrorMessage('oauth_failed')).toContain('Gagal terhubung ke Google');
    expect(googleAuthErrorMessage('email_unverified')).toContain('belum terverifikasi');
    expect(googleAuthErrorMessage('email_not_supported')).toContain('email dan password');
    expect(googleAuthErrorMessage('inactive')).toContain('tidak aktif');
    expect(googleAuthErrorMessage('kode_baru')).toBe(GOOGLE_AUTH_ERROR_FALLBACK);
    expect(googleAuthErrorMessage(null)).toBe(GOOGLE_AUTH_ERROR_FALLBACK);
  });
});
