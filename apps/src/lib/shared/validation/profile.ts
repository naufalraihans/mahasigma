import {
  CONFIRM_MISMATCH_MESSAGE,
  CONFIRM_REQUIRED_MESSAGE,
  validateName,
  validatePassword
} from '#lib/shared/validation/auth.ts';

export const CURRENT_PASSWORD_REQUIRED_MESSAGE = 'Password saat ini wajib diisi.';

export type ProfileFieldErrors = {
  name?: string;
};

export type ChangePasswordFieldErrors = {
  currentPassword?: string;
  newPassword?: string;
  confirmPassword?: string;
};

export type ChangePasswordValues = {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
};

/** Nama profil wajib non-kosong setelah trim (mengikuti PATCH /v1/user/profile). */
export function validateProfile(values: { name: string }): ProfileFieldErrors {
  const errors: ProfileFieldErrors = {};
  const name = validateName(values.name);
  if (name) errors.name = name;
  return errors;
}

/**
 * Ganti password: password saat ini wajib, password baru 8–72 byte (minimal 8 code point),
 * dan konfirmasi harus cocok.
 */
export function validateChangePassword(values: ChangePasswordValues): ChangePasswordFieldErrors {
  const errors: ChangePasswordFieldErrors = {};
  if (!values.currentPassword) errors.currentPassword = CURRENT_PASSWORD_REQUIRED_MESSAGE;

  const newPassword = validatePassword(values.newPassword, 'Password baru');
  if (newPassword) errors.newPassword = newPassword;

  if (!values.confirmPassword) errors.confirmPassword = CONFIRM_REQUIRED_MESSAGE;
  else if (values.confirmPassword !== values.newPassword) {
    errors.confirmPassword = CONFIRM_MISMATCH_MESSAGE;
  }
  return errors;
}
