import type { FieldError } from '#lib/api/errors.ts';

/**
 * Validasi murni untuk form auth. Aturan mengikuti kontrak backend:
 * - email format longgar (tidak mewajibkan TLD), trim sebelum kirim
 * - password minimal 8 code point DAN maksimal 72 byte UTF-8
 * - name trim non-empty tanpa batas panjang
 * - token dikirim mentah (tanpa trim/encode ulang); helper di sini hanya cek keberadaan
 */

export const PASSWORD_MIN_CODEPOINTS = 8;
export const PASSWORD_MAX_BYTES = 72;
export const DEFAULT_NEXT = '/dashboard';

export const EMAIL_REQUIRED_MESSAGE = 'Email wajib diisi.';
export const EMAIL_INVALID_MESSAGE = 'Format email tidak valid.';
export const EMAIL_COMMA_MESSAGE = 'Email tidak boleh mengandung koma.';
export const NAME_REQUIRED_MESSAGE = 'Nama wajib diisi.';
export const PASSWORD_REQUIRED_MESSAGE = 'Password wajib diisi.';
export const PASSWORD_MIN_MESSAGE = 'Password minimal 8 karakter.';
export const PASSWORD_MAX_BYTES_MESSAGE = 'Password maksimal 72 byte.';
export const CONFIRM_REQUIRED_MESSAGE = 'Konfirmasi password wajib diisi.';
export const CONFIRM_MISMATCH_MESSAGE = 'Konfirmasi password tidak cocok.';

export type AuthField = 'name' | 'email' | 'password' | 'confirmPassword' | 'token';
export type AuthFieldErrors = Partial<Record<AuthField, string>>;

export const AUTH_FIELDS: readonly AuthField[] = [
  'name',
  'email',
  'password',
  'confirmPassword',
  'token'
];

export function normalizeEmail(value: string): string {
  return value.trim();
}

export function normalizeName(value: string): string {
  return value.trim();
}

/** Email longgar: satu `@`, ada isi di kiri/kanan, tanpa spasi atau karakter kontrol. TLD tidak wajib. */
export function isValidEmail(value: string): boolean {
  const email = normalizeEmail(value);
  if (!email) return false;
  if (/[\u0000-\u001F\u007F-\u009F\s]/.test(email)) return false;
  return /^[^@]+@[^@]+$/.test(email);
}

export function validateEmail(value: string): string | null {
  if (!normalizeEmail(value)) return EMAIL_REQUIRED_MESSAGE;
  if (!isValidEmail(value)) return EMAIL_INVALID_MESSAGE;
  return null;
}

export function isValidName(value: string): boolean {
  return normalizeName(value).length > 0;
}

export function validateName(value: string): string | null {
  return isValidName(value) ? null : NAME_REQUIRED_MESSAGE;
}

/** Jumlah code point (setara rune count Go), bukan unit UTF-16. */
export function passwordCodepointCount(value: string): number {
  return Array.from(value).length;
}

/** Panjang byte UTF-8 (setara len([]byte(value)) Go). */
export function passwordByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

export function isValidPassword(value: string): boolean {
  return (
    passwordCodepointCount(value) >= PASSWORD_MIN_CODEPOINTS &&
    passwordByteLength(value) <= PASSWORD_MAX_BYTES
  );
}

export function validatePassword(value: string, label = 'Password'): string | null {
  if (!value) return label === 'Password' ? PASSWORD_REQUIRED_MESSAGE : `${label} wajib diisi.`;
  if (passwordCodepointCount(value) < PASSWORD_MIN_CODEPOINTS) {
    return label === 'Password' ? PASSWORD_MIN_MESSAGE : `${label} minimal 8 karakter.`;
  }
  if (passwordByteLength(value) > PASSWORD_MAX_BYTES) {
    return label === 'Password' ? PASSWORD_MAX_BYTES_MESSAGE : `${label} maksimal 72 byte.`;
  }
  return null;
}

export function validateConfirmPassword(password: string, confirm: string): string | null {
  if (!confirm) return CONFIRM_REQUIRED_MESSAGE;
  if (confirm !== password) return CONFIRM_MISMATCH_MESSAGE;
  return null;
}

export interface LoginValues {
  email: string;
  password: string;
}

export function validateLogin(values: LoginValues): AuthFieldErrors {
  const errors: AuthFieldErrors = {};
  const email = validateEmail(values.email);
  if (email) errors.email = email;
  if (!values.password) errors.password = PASSWORD_REQUIRED_MESSAGE;
  return errors;
}

export interface RegisterValues {
  name: string;
  email: string;
  password: string;
  confirmPassword: string;
}

export interface RegisterSubmissionInput {
  name: string;
  email: string;
  password: string;
}

export type RegisterSubmission<T> =
  | { errors: AuthFieldErrors; submitted: false }
  | { errors: AuthFieldErrors; submitted: true; result: T };

export function validateRegister(values: RegisterValues): AuthFieldErrors {
  const errors: AuthFieldErrors = {};
  const name = validateName(values.name);
  if (name) errors.name = name;
  const email = normalizeEmail(values.email).includes(',')
    ? EMAIL_COMMA_MESSAGE
    : validateEmail(values.email);
  if (email) errors.email = email;
  const password = validatePassword(values.password);
  if (password) errors.password = password;
  const confirm = validateConfirmPassword(values.password, values.confirmPassword);
  if (confirm) errors.confirmPassword = confirm;
  return errors;
}

/** Panggil API pendaftaran hanya setelah seluruh validasi lokal lolos. */
export function submitRegisterIfValid<T>(
  values: RegisterValues,
  submit: (input: RegisterSubmissionInput) => T
): RegisterSubmission<T> {
  const errors = validateRegister(values);
  if (Object.keys(errors).length > 0) return { errors, submitted: false };

  return {
    errors,
    submitted: true,
    result: submit({
      name: normalizeName(values.name),
      email: normalizeEmail(values.email),
      password: values.password
    })
  };
}

export interface ResetPasswordValues {
  password: string;
  confirmPassword: string;
}

export function validateResetPassword(values: ResetPasswordValues): AuthFieldErrors {
  const errors: AuthFieldErrors = {};
  const password = validatePassword(values.password);
  if (password) errors.password = password;
  const confirm = validateConfirmPassword(values.password, values.confirmPassword);
  if (confirm) errors.confirmPassword = confirm;
  return errors;
}

export function firstErrorField(
  errors: AuthFieldErrors,
  order: readonly AuthField[]
): AuthField | null {
  for (const field of order) {
    if (errors[field]) return field;
  }
  return null;
}

/** Petakan `error.details` backend ke field form yang dikenal; field lain diabaikan. */
export function mapFieldErrors(
  details: readonly FieldError[],
  allowed: readonly AuthField[] = AUTH_FIELDS
): AuthFieldErrors {
  const errors: AuthFieldErrors = {};
  const allowedSet = new Set<string>(allowed);
  for (const detail of details) {
    if (!allowedSet.has(detail.field)) continue;
    const field = detail.field as AuthField;
    if (errors[field]) continue;
    const message = detail.message.trim();
    if (message) errors[field] = message;
  }
  return errors;
}

/**
 * `next` hanya boleh path internal: diawali `/`, bukan `//`, tanpa backslash,
 * tanpa karakter kontrol, dan tetap origin yang sama setelah di-resolve.
 */
export function isSafeNext(raw: unknown): raw is string {
  if (typeof raw !== 'string' || raw.length === 0) return false;
  if (!raw.startsWith('/') || raw.startsWith('//')) return false;
  if (raw.includes('\\')) return false;
  if (/[\u0000-\u001F\u007F-\u009F]/.test(raw)) return false;
  try {
    const url = new URL(raw, 'https://mahasigma.cloud');
    if (url.origin !== 'https://mahasigma.cloud') return false;
  } catch {
    return false;
  }
  return true;
}

export function safeNext(raw: string | null | undefined, fallback = DEFAULT_NEXT): string {
  return isSafeNext(raw) ? raw : fallback;
}

/** Nilai `next` yang aman dibawa di query; null bila kosong/tidak aman. */
export function nextQueryValue(raw: string | null | undefined): string | null {
  return isSafeNext(raw) ? raw : null;
}

/**
 * Token dikirim mentah ke API. Fungsi ini hanya mengecek keberadaan token
 * (string non-kosong setelah trim) tanpa mengubah nilainya.
 */
export function hasToken(value: string | null | undefined): value is string {
  return typeof value === 'string' && value.trim().length > 0;
}

export function isValidToken(value: string | null | undefined): boolean {
  return hasToken(value);
}

export function validateToken(value: string | null | undefined): string | null {
  return hasToken(value) ? null : 'Token wajib diisi.';
}

type QueryParam = [key: string, value: string | null | undefined];

function buildAuthPath(path: string, params: QueryParam[]): string {
  const search = new URLSearchParams();
  for (const [key, value] of params) {
    if (value !== null && value !== undefined && value !== '') search.set(key, value);
  }
  const query = search.toString();
  return query ? `${path}?${query}` : path;
}

export interface AuthLinkOptions {
  email?: string | null;
  next?: string | null;
  reset?: boolean;
}

export function loginHref(options: AuthLinkOptions = {}): string {
  const email = options.email ? normalizeEmail(options.email) : '';
  return buildAuthPath('/login', [
    ['reset', options.reset ? '1' : null],
    ['email', email || null],
    ['next', nextQueryValue(options.next)]
  ]);
}

export function registerHref(options: Omit<AuthLinkOptions, 'reset'> = {}): string {
  const email = options.email ? normalizeEmail(options.email) : '';
  return buildAuthPath('/register', [
    ['email', email || null],
    ['next', nextQueryValue(options.next)]
  ]);
}

export function verifyEmailHref(options: Omit<AuthLinkOptions, 'reset'> = {}): string {
  const email = options.email ? normalizeEmail(options.email) : '';
  return buildAuthPath('/verify-email', [
    ['email', email || null],
    ['next', nextQueryValue(options.next)]
  ]);
}

export function forgetPasswordHref(
  options: Pick<AuthLinkOptions, 'email' | 'next'> = {}
): string {
  const email = options.email ? normalizeEmail(options.email) : '';
  return buildAuthPath('/forget-password', [
    ['email', email || null],
    ['next', nextQueryValue(options.next)]
  ]);
}

export type PasswordStrengthLevel = 'empty' | 'invalid' | 'weak' | 'medium' | 'strong';

export interface PasswordStrength {
  level: PasswordStrengthLevel;
  label: string;
  hint: string;
  valid: boolean;
  codepoints: number;
  bytes: number;
  checks: {
    minLength: boolean;
    maxBytes: boolean;
  };
}

/** Perkiraan kekuatan lokal (bukan pemeriksaan server); selalu punya label teks. */
export function passwordStrength(password: string): PasswordStrength {
  const codepoints = passwordCodepointCount(password);
  const bytes = passwordByteLength(password);
  const minLength = codepoints >= PASSWORD_MIN_CODEPOINTS;
  const maxBytes = bytes <= PASSWORD_MAX_BYTES;
  const checks = { minLength, maxBytes };

  if (password.length === 0) {
    return {
      level: 'empty',
      label: 'Belum diisi',
      hint: 'Minimal 8 karakter dan maksimal 72 byte.',
      valid: false,
      codepoints,
      bytes,
      checks
    };
  }

  if (!minLength) {
    return {
      level: 'invalid',
      label: 'Terlalu pendek',
      hint: 'Tambahkan karakter sampai minimal 8 karakter.',
      valid: false,
      codepoints,
      bytes,
      checks
    };
  }

  if (!maxBytes) {
    return {
      level: 'invalid',
      label: 'Terlalu panjang',
      hint: 'Maksimal 72 byte. Persingkat password kamu.',
      valid: false,
      codepoints,
      bytes,
      checks
    };
  }

  let variety = 0;
  if (/[a-z]/.test(password)) variety += 1;
  if (/[A-Z]/.test(password)) variety += 1;
  if (/\d/.test(password)) variety += 1;
  if (/[^A-Za-z0-9]/.test(password)) variety += 1;

  let score = 1;
  if (codepoints >= 12) score += 1;
  if (variety >= 2) score += 1;
  if (variety >= 3) score += 1;
  if (variety >= 4 && codepoints >= 10) score += 1;

  if (score <= 1) {
    return {
      level: 'weak',
      label: 'Lemah',
      hint: 'Coba campur huruf besar, angka, atau simbol dan buat lebih panjang.',
      valid: true,
      codepoints,
      bytes,
      checks
    };
  }

  if (score <= 3) {
    return {
      level: 'medium',
      label: 'Sedang',
      hint: 'Sudah memenuhi syarat. Tambah variasi karakter agar lebih kuat.',
      valid: true,
      codepoints,
      bytes,
      checks
    };
  }

  return {
    level: 'strong',
    label: 'Kuat',
    hint: 'Sudah memenuhi syarat dan sulit ditebak.',
    valid: true,
    codepoints,
    bytes,
    checks
  };
}
