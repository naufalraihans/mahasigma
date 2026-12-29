<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { register } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import { googleStartUrl } from '#lib/api/google-oauth.ts';
  import type { User } from '#lib/api/types.ts';
  import { createRateLimitCountdown } from '#lib/auth/countdown.svelte.ts';
  import {
    NETWORK_FALLBACK,
    mapValidationError,
    rateLimitMessage,
    serverMessage,
    unexpectedErrorMessage
  } from '#lib/auth/errors.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import FormField from '#lib/shared/components/FormField.svelte';
  import Input from '#lib/shared/components/Input.svelte';
  import {
    firstErrorField,
    submitRegisterIfValid,
    verifyEmailHref,
    type AuthField,
    type AuthFieldErrors
  } from '#lib/shared/validation/auth.ts';
  import GoogleAuthButton from './GoogleAuthButton.svelte';
  import PasswordStrengthHint from './PasswordStrengthHint.svelte';

  interface Props {
    initialEmail?: string;
    next?: string | null;
    onSuccess: (user: User) => void | Promise<void>;
  }

  let { initialEmail = '', next = null, onSuccess }: Props = $props();

  const FIELD_ORDER: AuthField[] = ['name', 'email', 'password', 'confirmPassword'];
  const API_FIELDS: AuthField[] = ['name', 'email', 'password'];
  const FIELD_IDS: Partial<Record<AuthField, string>> = {
    name: 'register-name',
    email: 'register-email',
    password: 'register-password',
    confirmPassword: 'register-confirm-password'
  };
  const BANNER_ID = 'register-error';

  let name = $state('');
  let email = $state(untrack(() => initialEmail));
  let password = $state('');
  let confirmPassword = $state('');
  let errors = $state<AuthFieldErrors>({});
  let formError = $state('');
  let deliveryUncertain = $state(false);
  let busy = $state(false);
  const countdown = createRateLimitCountdown();

  let lastInitialEmail = untrack(() => initialEmail);
  $effect(() => {
    if (initialEmail !== lastInitialEmail) {
      lastInitialEmail = initialEmail;
      email = initialEmail;
    }
  });

  async function focusField(field: AuthField): Promise<void> {
    await tick();
    const id = FIELD_IDS[field];
    if (id) document.getElementById(id)?.focus();
  }

  async function focusError(): Promise<void> {
    await tick();
    document.getElementById(BANNER_ID)?.focus();
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || countdown.active) return;

    formError = '';
    deliveryUncertain = false;
    const attempt = submitRegisterIfValid(
      { name, email, password, confirmPassword },
      (input) => {
        busy = true;
        return register(input);
      }
    );
    errors = attempt.errors;
    if (!attempt.submitted) {
      const firstInvalid = firstErrorField(attempt.errors, FIELD_ORDER);
      if (firstInvalid) await focusField(firstInvalid);
      return;
    }

    let user: User;
    try {
      user = await attempt.result;
    } catch (error) {
      busy = false;
      if (error instanceof ApiError) {
        if (error.status === 429) {
          formError = rateLimitMessage(error);
          countdown.start();
          await focusError();
          return;
        }
        if (error.status === 409) {
          errors = { email: error.message.trim() || 'Email sudah terdaftar' };
          formError = '';
          await focusField('email');
          return;
        }
        if (error.status === 422) {
          const mapped = mapValidationError(error, API_FIELDS);
          errors = mapped.fields;
          const field = firstErrorField(mapped.fields, API_FIELDS);
          if (field) {
            formError = '';
            await focusField(field);
          } else {
            formError = mapped.general;
            await focusError();
          }
          return;
        }
        if (error.status >= 500) {
          // 500 bisa berarti akun & token sudah tersimpan tapi email verifikasi gagal dikirim.
          formError = serverMessage(error);
          deliveryUncertain = true;
          await focusError();
          return;
        }
        if (error.status === 0) {
          formError = NETWORK_FALLBACK;
          deliveryUncertain = true;
          await focusError();
          return;
        }
      }
      formError = unexpectedErrorMessage(error, 'Pendaftaran gagal. Coba lagi ya.');
      await focusError();
      return;
    }

    try {
      await onSuccess(user);
    } catch {
      busy = false;
    }
  }
</script>

<div class="space-y-4">
  <form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={busy}>
    {#if formError}
      <ErrorBanner id={BANNER_ID} message={formError} />
    {/if}

    {#if deliveryUncertain}
      <div class="rounded-xl border border-primary/20 bg-surface/80 px-4 py-3 text-sm leading-relaxed">
        <p class="font-medium text-foreground">Akun kamu mungkin sudah terbuat.</p>
        <p class="mt-1 text-muted-foreground">
          Email verifikasi gagal terkirim. Jangan daftar ulang dulu, coba cek kotak masuk dan folder spam,
          atau kirim ulang email verifikasi.
        </p>
        <a
          href={verifyEmailHref({ email, next })}
          class="mt-2 inline-flex min-h-11 items-center font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Buka halaman verifikasi &amp; kirim ulang
        </a>
      </div>
    {/if}

    <FormField id="register-name" label="Nama lengkap" error={errors.name} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="name"
          type="text"
          autocomplete="name"
          placeholder="Nama kamu"
          bind:value={name}
          invalid={invalid}
          aria-describedby={describedBy}
          disabled={busy}
          required
        />
      {/snippet}
    </FormField>

    <FormField id="register-email" label="Email" error={errors.email} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="email"
          type="email"
          autocomplete="email"
          inputmode="email"
          placeholder="nama@email.com"
          bind:value={email}
          invalid={invalid}
          aria-describedby={describedBy}
          disabled={busy}
          required
        />
      {/snippet}
    </FormField>

    <FormField id="register-password" label="Password" error={errors.password} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="password"
          type="password"
          autocomplete="new-password"
          placeholder="Buat password yang kuat"
          bind:value={password}
          invalid={invalid}
          aria-describedby={[describedBy, 'register-password-strength'].filter(Boolean).join(' ') ||
            undefined}
          disabled={busy}
          required
        />
        <div class="pt-1.5">
          <PasswordStrengthHint password={password} id="register-password-strength" />
        </div>
      {/snippet}
    </FormField>

    <FormField id="register-confirm-password" label="Konfirmasi password" error={errors.confirmPassword} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="confirm_password"
          type="password"
          autocomplete="new-password"
          placeholder="Ulangi password kamu"
          bind:value={confirmPassword}
          invalid={invalid}
          aria-describedby={describedBy}
          disabled={busy}
          required
        />
      {/snippet}
    </FormField>

    <Button type="submit" class="w-full" loading={busy} disabled={countdown.active}>
      {#if countdown.active}
        Coba lagi dalam {countdown.remaining} detik
      {:else}
        Daftar sekarang
      {/if}
    </Button>

    {#if countdown.active}
      <p class="text-center text-xs leading-relaxed text-muted-foreground">
        Terlalu banyak percobaan. Tombol bisa dipakai lagi setelah hitung mundur selesai.
      </p>
    {/if}
  </form>

  <div class="flex items-center gap-3" aria-hidden="true">
    <span class="h-px flex-1 bg-border"></span>
    <span class="text-xs font-medium tracking-[0.12em] text-muted-foreground uppercase">atau</span>
    <span class="h-px flex-1 bg-border"></span>
  </div>

  <GoogleAuthButton
    id="google-register"
    href={googleStartUrl(next || '/dashboard')}
    label="Daftar dengan Google"
    ariaLabel="Daftar dengan Google"
  />

  <p class="text-center text-xs leading-relaxed text-muted-foreground">
    Pakai akun Google: akun baru langsung terverifikasi tanpa perlu cek email.
  </p>
</div>
