import { describe, expect, test } from 'bun:test';
import { buildAuthMarkerCookie } from '#lib/stores/session-marker.ts';
import {
  DEFAULT_NEXT,
  EMAIL_COMMA_MESSAGE,
  EMAIL_INVALID_MESSAGE,
  EMAIL_REQUIRED_MESSAGE,
  PASSWORD_MAX_BYTES,
  PASSWORD_MIN_CODEPOINTS,
  firstErrorField,
  forgetPasswordHref,
  hasToken,
  isSafeNext,
  isValidEmail,
  isValidName,
  isValidPassword,
  isValidToken,
  loginHref,
  mapFieldErrors,
  nextQueryValue,
  normalizeEmail,
  normalizeName,
  passwordByteLength,
  passwordCodepointCount,
  passwordStrength,
  registerHref,
  safeNext,
  submitRegisterIfValid,
  validateConfirmPassword,
  validateEmail,
  validateLogin,
  validateName,
  validatePassword,
  validateRegister,
  validateResetPassword,
  validateToken,
  verifyEmailHref
} from '#lib/shared/validation/auth.ts';

describe('validasi email (longgar, tanpa wajib TLD)', () => {
  test('menerima email umum, plus tag, dan domain tanpa TLD', () => {
    expect(isValidEmail('budi@example.com')).toBe(true);
    expect(isValidEmail('budi.santoso+snbt@example.co.id')).toBe(true);
    expect(isValidEmail('user@localhost')).toBe(true);
    expect(isValidEmail('  budi@example.com  ')).toBe(true);
    expect(validateEmail('budi@localhost')).toBeNull();
  });

  test('menolak email kosong, tanpa @, spasi, dan karakter kontrol', () => {
    expect(validateEmail('')).toBe(EMAIL_REQUIRED_MESSAGE);
    expect(validateEmail('   ')).toBe(EMAIL_REQUIRED_MESSAGE);
    expect(validateEmail('budi')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi@')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('@example.com')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi@@example.com')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi@example.com@evil.com')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi santoso@example.com')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi@exa\nmple.com')).toBe(EMAIL_INVALID_MESSAGE);
    expect(validateEmail('budi@example.com\n')).toBeNull();
    expect(isValidEmail('')).toBe(false);
    expect(normalizeEmail('  Budi@Example.com ')).toBe('Budi@Example.com');
  });
});

describe('validasi password: minimal 8 code point dan maksimal 72 byte UTF-8', () => {
  test('batas bawah 8 code point', () => {
    expect(PASSWORD_MIN_CODEPOINTS).toBe(8);
    expect(passwordCodepointCount('1234567')).toBe(7);
    expect(passwordCodepointCount('12345678')).toBe(8);
    expect(isValidPassword('1234567')).toBe(false);
    expect(isValidPassword('12345678')).toBe(true);
    expect(validatePassword('')).toContain('wajib diisi');
    expect(validatePassword('1234567')).toContain('minimal 8 karakter');
    expect(validatePassword('12345678')).toBeNull();
  });

  test('menghitung byte UTF-8, bukan jumlah karakter', () => {
    expect(PASSWORD_MAX_BYTES).toBe(72);
    expect(passwordByteLength('abc')).toBe(3);
    expect(passwordByteLength('é')).toBe(2);
    expect(passwordByteLength('😀')).toBe(4);
    expect(passwordByteLength('é'.repeat(37))).toBe(74);
    expect(passwordCodepointCount('é'.repeat(37))).toBe(37);
  });

  test('multibyte "é" x 37 ditolak meski 37 code point', () => {
    const tooLong = 'é'.repeat(37);
    expect(isValidPassword(tooLong)).toBe(false);
    expect(validatePassword(tooLong)).toContain('72 byte');
    // 36 x "é" = 72 byte tepat: masih diterima.
    expect(isValidPassword('é'.repeat(36))).toBe(true);
    expect(validatePassword('é'.repeat(36))).toBeNull();
  });

  test('emoji multibyte mengikuti batas byte yang sama', () => {
    // 8 emoji = 8 code point, 32 byte -> valid.
    expect(isValidPassword('😀'.repeat(8))).toBe(true);
    // 19 emoji = 19 code point, 76 byte -> ditolak.
    expect(isValidPassword('😀'.repeat(19))).toBe(false);
    // 18 emoji = 72 byte -> valid.
    expect(isValidPassword('😀'.repeat(18))).toBe(true);
  });

  test('password ASCII 72 byte valid, 73 byte ditolak', () => {
    expect(isValidPassword('a'.repeat(72))).toBe(true);
    expect(isValidPassword('a'.repeat(73))).toBe(false);
    expect(validatePassword('a'.repeat(73))).toContain('72 byte');
  });
});

describe('validasi nama dan konfirmasi password', () => {
  test('nama di-trim dan harus non-empty tanpa batas panjang', () => {
    expect(normalizeName('  Budi Santoso  ')).toBe('Budi Santoso');
    expect(isValidName('Budi')).toBe(true);
    expect(isValidName('A')).toBe(true);
    expect(isValidName('   ')).toBe(false);
    expect(isValidName('')).toBe(false);
    expect(validateName('  \t\n ')).toContain('wajib diisi');
    expect(validateName('Budi')).toBeNull();
    expect(isValidName('N'.repeat(300))).toBe(true);
  });

  test('konfirmasi harus terisi dan sama persis', () => {
    expect(validateConfirmPassword('rahasia123', '')).toContain('wajib diisi');
    expect(validateConfirmPassword('rahasia123', 'rahasia124')).toBe(
      'Konfirmasi password tidak cocok.'
    );
    expect(validateConfirmPassword('rahasia123', 'rahasia123')).toBeNull();
  });

  test('validateLogin, validateRegister, validateResetPassword', () => {
    expect(validateLogin({ email: '', password: '' })).toEqual({
      email: EMAIL_REQUIRED_MESSAGE,
      password: 'Password wajib diisi.'
    });
    // Login cukup password non-kosong (tidak memaksa aturan panjang password baru).
    expect(validateLogin({ email: 'budi@example.com', password: 'x' })).toEqual({});

    const registerErrors = validateRegister({
      name: '  ',
      email: 'bukan-email',
      password: 'pendek',
      confirmPassword: 'beda'
    });
    expect(Object.keys(registerErrors).sort()).toEqual([
      'confirmPassword',
      'email',
      'name',
      'password'
    ]);
    expect(
      validateRegister({
        name: 'Budi',
        email: 'budi@example.com',
        password: 'rahasia123',
        confirmPassword: 'rahasia123'
      })
    ).toEqual({});

    const resetErrors = validateResetPassword({ password: 'é'.repeat(37), confirmPassword: 'x' });
    expect(resetErrors.password).toContain('72 byte');
    expect(resetErrors.confirmPassword).toBe('Konfirmasi password tidak cocok.');
    expect(
      validateResetPassword({ password: 'passwordBaru1', confirmPassword: 'passwordBaru1' })
    ).toEqual({});
  });

  test('koma pada email register ditolak sebelum callback API dipanggil', async () => {
    let requestCount = 0;
    const submit = () => {
      requestCount += 1;
      return Promise.resolve('submitted');
    };
    const registerValues = {
      name: 'Budi',
      email: 'budi@example.com,',
      password: 'valid-test-value',
      confirmPassword: 'valid-test-value'
    };

    const invalid = submitRegisterIfValid(registerValues, submit);
    expect(invalid.submitted).toBe(false);
    expect(invalid.errors.email).toBe(EMAIL_COMMA_MESSAGE);
    expect(requestCount).toBe(0);

    const valid = submitRegisterIfValid(
      { ...registerValues, email: 'budi@example.com' },
      submit
    );
    expect(valid.submitted).toBe(true);
    expect(valid.errors).toEqual({});
    if (valid.submitted) await valid.result;
    expect(requestCount).toBe(1);
  });
});

describe('safeNext dan helper link', () => {
  test('menolak URL eksternal, protocol-relative, backslash, dan karakter kontrol', () => {
    expect(safeNext('https://evil.example')).toBe(DEFAULT_NEXT);
    expect(safeNext('http://evil.example/login')).toBe(DEFAULT_NEXT);
    expect(safeNext('//evil.example')).toBe(DEFAULT_NEXT);
    expect(safeNext('/\\evil.example')).toBe(DEFAULT_NEXT);
    expect(safeNext('/path\\to')).toBe(DEFAULT_NEXT);
    expect(safeNext('javascript:alert(1)')).toBe(DEFAULT_NEXT);
    expect(safeNext('dashboard')).toBe(DEFAULT_NEXT);
    expect(safeNext('/foo\nbar')).toBe(DEFAULT_NEXT);
    expect(safeNext('/foo\tbar')).toBe(DEFAULT_NEXT);
    expect(safeNext(' /transaksi')).toBe(DEFAULT_NEXT);
    expect(safeNext('')).toBe(DEFAULT_NEXT);
    expect(safeNext(null)).toBe(DEFAULT_NEXT);
    expect(safeNext(undefined)).toBe(DEFAULT_NEXT);
    expect(safeNext('https://evil.example', '/fallback')).toBe('/fallback');
    expect(isSafeNext('https://evil.example')).toBe(false);
    expect(isSafeNext('//evil.example')).toBe(false);
    expect(isSafeNext('/\\evil.example')).toBe(false);
  });

  test('menerima path internal termasuk query dan hash', () => {
    expect(safeNext('/transaksi?x=1')).toBe('/transaksi?x=1');
    expect(safeNext('/transaksi?x=1#detail')).toBe('/transaksi?x=1#detail');
    expect(safeNext('/dashboard')).toBe('/dashboard');
    expect(safeNext('/tryout/utbk/kerjakan?attempt=12#soal-3')).toBe(
      '/tryout/utbk/kerjakan?attempt=12#soal-3'
    );
    expect(isSafeNext('/transaksi?x=1')).toBe(true);
    expect(nextQueryValue('/transaksi?x=1')).toBe('/transaksi?x=1');
    expect(nextQueryValue('https://evil.example')).toBeNull();
  });

  test('helper link hanya membawa next yang aman dan meng-encode query', () => {
    expect(loginHref()).toBe('/login');
    expect(loginHref({ reset: true })).toBe('/login?reset=1');
    expect(loginHref({ next: '/transaksi?x=1' })).toBe('/login?next=%2Ftransaksi%3Fx%3D1');
    expect(loginHref({ next: 'https://evil.example' })).toBe('/login');
    expect(loginHref({ next: '//evil.example', email: 'budi@example.com' })).toBe(
      '/login?email=budi%40example.com'
    );
    expect(registerHref({ email: ' budi@example.com ', next: '/tryout' })).toBe(
      '/register?email=budi%40example.com&next=%2Ftryout'
    );
    expect(verifyEmailHref({ email: 'budi@example.com', next: '/\\evil' })).toBe(
      '/verify-email?email=budi%40example.com'
    );
    expect(forgetPasswordHref({ email: 'budi@example.com' })).toBe(
      '/forget-password?email=budi%40example.com'
    );
  });
});

describe('token dan field error mapping', () => {
  test('token dicek keberadaannya tanpa diubah (dikirim mentah)', () => {
    const raw = 'usr_abc+/= token';
    expect(hasToken(raw)).toBe(true);
    expect(isValidToken(raw)).toBe(true);
    expect(validateToken(raw)).toBeNull();
    expect(hasToken('')).toBe(false);
    expect(hasToken('   ')).toBe(false);
    expect(hasToken(null)).toBe(false);
    expect(hasToken(undefined)).toBe(false);
    expect(validateToken('  ')).toBe('Token wajib diisi.');
  });

  test('mapFieldErrors memetakan details[] ke field yang dikenal', () => {
    const details = [
      { field: 'email', message: 'Format email tidak valid' },
      { field: 'password', message: 'Password harus 8-72 byte dan minimal 8 karakter' },
      { field: 'body', message: 'Request JSON tidak valid' },
      { field: 'email', message: 'Duplikat kedua diabaikan' }
    ];
    expect(mapFieldErrors(details, ['email', 'password'])).toEqual({
      email: 'Format email tidak valid',
      password: 'Password harus 8-72 byte dan minimal 8 karakter'
    });
    expect(mapFieldErrors([{ field: 'token', message: 'Token wajib diisi' }])).toEqual({
      token: 'Token wajib diisi'
    });
    expect(mapFieldErrors([{ field: 'body', message: 'x' }], ['email'])).toEqual({});
    expect(mapFieldErrors([], ['email'])).toEqual({});
  });

  test('firstErrorField mengikuti urutan field form', () => {
    const errors = { confirmPassword: 'c', email: 'e' };
    expect(firstErrorField(errors, ['name', 'email', 'password', 'confirmPassword'])).toBe('email');
    expect(firstErrorField(errors, ['name', 'password', 'confirmPassword'])).toBe('confirmPassword');
    expect(firstErrorField({}, ['email'])).toBeNull();
  });
});

describe('kekuatan password (teks, bukan warna)', () => {
  test('kosong, terlalu pendek, dan terlalu panjang punya label teks', () => {
    const empty = passwordStrength('');
    expect(empty.level).toBe('empty');
    expect(empty.valid).toBe(false);
    expect(empty.label).toBe('Belum diisi');
    expect(empty.checks).toEqual({ minLength: false, maxBytes: true });

    const short = passwordStrength('abc');
    expect(short.level).toBe('invalid');
    expect(short.valid).toBe(false);
    expect(short.label).toBe('Terlalu pendek');
    expect(short.checks.minLength).toBe(false);

    const long = passwordStrength('é'.repeat(37));
    expect(long.level).toBe('invalid');
    expect(long.valid).toBe(false);
    expect(long.label).toBe('Terlalu panjang');
    expect(long.checks).toEqual({ minLength: true, maxBytes: false });
    expect(long.hint).toContain('72 byte');
  });

  test('mengelompokkan password valid menjadi Lemah/Sedang/Kuat dengan label terbaca', () => {
    const weak = passwordStrength('abcdefgh');
    expect(weak.valid).toBe(true);
    expect(weak.label).toBe('Lemah');
    expect(weak.checks).toEqual({ minLength: true, maxBytes: true });

    const medium = passwordStrength('Abcdefgh');
    expect(medium.valid).toBe(true);
    expect(medium.label).toBe('Sedang');

    const strong = passwordStrength('Abcdefgh123!');
    expect(strong.valid).toBe(true);
    expect(strong.label).toBe('Kuat');
    expect(strong.codepoints).toBe(12);
    expect(strong.bytes).toBe(12);
    expect(strong.hint.length).toBeGreaterThan(0);
  });
});

describe('cookie penanda session', () => {
  test('Path=/ dan SameSite=Lax; Secure hanya untuk https; clear memakai Max-Age=0', () => {
    expect(buildAuthMarkerCookie({ secure: false })).toBe(
      'mahasigma_authed=1; Path=/; SameSite=Lax'
    );
    expect(buildAuthMarkerCookie({ secure: true })).toBe(
      'mahasigma_authed=1; Path=/; SameSite=Lax; Secure'
    );
    const cleared = buildAuthMarkerCookie({ secure: false, clear: true });
    expect(cleared).toBe('mahasigma_authed=; Path=/; SameSite=Lax; Max-Age=0');
    expect(buildAuthMarkerCookie({ secure: true, clear: true })).toContain('Secure');
  });
});
