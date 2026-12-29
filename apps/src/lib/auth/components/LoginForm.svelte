<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { login } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import { googleStartUrl } from '#lib/api/google-oauth.ts';
  import type { User } from '#lib/api/types.ts';
  import { createRateLimitCountdown } from '#lib/auth/countdown.svelte.ts';
  import {
    mapValidationError,
    rateLimitMessage,
    unexpectedErrorMessage
  } from '#lib/auth/errors.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import FormField from '#lib/shared/components/FormField.svelte';
  import Input from '#lib/shared/components/Input.svelte';
  import {
    firstErrorField,
    forgetPasswordHref,
    safeNext,
    validateLogin,
    type AuthField,
    type AuthFieldErrors
  } from '#lib/shared/validation/auth.ts';
  import GoogleAuthButton from './GoogleAuthButton.svelte';

  interface Props {
    initialEmail?: string;
    next?: string | null;
    onSuccess: (user: User) => void | Promise<void>;
  }

  let { initialEmail = '', next = null, onSuccess }: Props = $props();

  const FIELD_ORDER: AuthField[] = ['email', 'password'];
  const FIELD_IDS: Partial<Record<AuthField, string>> = {
    email: 'login-email',
    password: 'login-password'
  };
  const BANNER_ID = 'login-error';

  let email = $state(untrack(() => initialEmail));
  let password = $state('');
  let errors = $state<AuthFieldErrors>({});
  let formError = $state('');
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
    const nextErrors = validateLogin({ email, password });
    errors = nextErrors;
    const firstInvalid = firstErrorField(nextErrors, FIELD_ORDER);
    if (firstInvalid) {
      await focusField(firstInvalid);
      return;
    }

    busy = true;
    let user: User;
    try {
      user = await login({ email: email.trim(), password });
    } catch (error) {
      busy = false;
      if (error instanceof ApiError) {
        if (error.status === 429) {
          formError = rateLimitMessage(error);
          countdown.start();
          await focusError();
          return;
        }
        if (error.status === 422) {
          const mapped = mapValidationError(error, FIELD_ORDER);
          errors = mapped.fields;
          const field = firstErrorField(mapped.fields, FIELD_ORDER);
          if (field) {
            formError = '';
            await focusField(field);
          } else {
            formError = mapped.general;
            await focusError();
          }
          return;
        }
        if (error.status === 401) {
          formError = 'Email atau password salah.';
          await focusError();
          return;
        }
      }
      formError = unexpectedErrorMessage(error, 'Gagal masuk. Coba lagi ya.');
      await focusError();
      return;
    }

    // Sukses: biarkan tombol tetap sibuk sampai halaman tujuan berpindah.
    try {
      await onSuccess(user);
    } catch (error) {
      busy = false;
      formError = unexpectedErrorMessage(
        error,
        'Gagal mengalihkan ke halaman tujuan. Coba lagi ya.'
      );
      await focusError();
    }
  }
</script>

<div class="space-y-4">
  <form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={busy}>
    {#if formError}
      <ErrorBanner id={BANNER_ID} message={formError} />
    {/if}

    <FormField id="login-email" label="Email" error={errors.email} required>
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

    <div class="space-y-1.5">
      <FormField id="login-password" label="Password" error={errors.password} required>
        {#snippet children({ inputId, describedBy, invalid })}
          <Input
            id={inputId}
            name="password"
            type="password"
            autocomplete="current-password"
            placeholder="Masukkan password kamu"
            bind:value={password}
            invalid={invalid}
            aria-describedby={describedBy}
            disabled={busy}
            required
          />
        {/snippet}
      </FormField>

      <div class="flex justify-end">
        <a
          href={forgetPasswordHref({ email, next })}
          class="inline-flex min-h-11 items-center rounded-md px-1 text-sm font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Lupa password?
        </a>
      </div>
    </div>

    <Button type="submit" class="w-full" loading={busy} disabled={countdown.active}>
      {#if countdown.active}
        Coba lagi dalam {countdown.remaining} detik
      {:else}
        Masuk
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
    id="google-login"
    href={googleStartUrl(safeNext(next))}
    label="Masuk dengan Google"
    ariaLabel="Masuk dengan Google"
    disabled={busy}
  />
</div>
