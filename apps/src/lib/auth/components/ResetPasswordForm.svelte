<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { CircleAlert } from 'lucide-svelte';
  import { resetPassword } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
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
    hasToken,
    validateResetPassword,
    type AuthField,
    type AuthFieldErrors
  } from '#lib/shared/validation/auth.ts';
  import PasswordStrengthHint from './PasswordStrengthHint.svelte';

  interface Props {
    token?: string | null;
    onSuccess: () => void | Promise<void>;
  }

  let { token = null, onSuccess }: Props = $props();

  const FIELD_ORDER: AuthField[] = ['password', 'confirmPassword'];
  const API_FIELDS: AuthField[] = ['password'];
  const FIELD_IDS: Partial<Record<AuthField, string>> = {
    password: 'reset-password',
    confirmPassword: 'reset-confirm-password'
  };
  const BANNER_ID = 'reset-error';

  let password = $state('');
  let confirmPassword = $state('');
  let errors = $state<AuthFieldErrors>({});
  let formError = $state('');
  let invalidTokenValue = $state<string | null>(null);
  let busy = $state(false);
  const countdown = createRateLimitCountdown();

  const tokenValue = $derived(token ?? '');
  const tokenUsable = $derived(hasToken(tokenValue) && invalidTokenValue !== tokenValue);

  let lastToken = untrack(() => tokenValue);
  $effect(() => {
    if (tokenValue !== lastToken) {
      lastToken = tokenValue;
      password = '';
      confirmPassword = '';
      errors = {};
      formError = '';
      countdown.stop();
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
    if (busy || countdown.active || !tokenUsable) return;

    formError = '';
    const nextErrors = validateResetPassword({ password, confirmPassword });
    errors = nextErrors;
    const firstInvalid = firstErrorField(nextErrors, FIELD_ORDER);
    if (firstInvalid) {
      await focusField(firstInvalid);
      return;
    }

    const rawToken = tokenValue;
    busy = true;
    try {
      // Token dikirim mentah tanpa trim/encode ulang; password tidak pernah disimpan.
      await resetPassword({ token: rawToken, password });
    } catch (error) {
      busy = false;
      if (error instanceof ApiError) {
        if (error.status === 429) {
          formError = rateLimitMessage(error);
          countdown.start();
          await focusError();
          return;
        }
        if (
          error.status === 400 ||
          (error.status === 422 && error.details.some((detail) => detail.field === 'token'))
        ) {
          invalidTokenValue = rawToken;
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
      }
      formError = unexpectedErrorMessage(error, 'Password gagal direset. Coba lagi ya.');
      await focusError();
      return;
    }

    try {
      await onSuccess();
    } catch {
      busy = false;
    }
  }
</script>

{#if !tokenUsable}
  <div class="space-y-5">
    <div
      class="rounded-2xl border border-destructive/25 bg-destructive/5 p-4 text-center sm:p-5"
      role="alert"
    >
      <span
        class="mx-auto mb-3 flex size-11 items-center justify-center rounded-full bg-destructive/10 text-destructive"
        aria-hidden="true"
      >
        <CircleAlert size={22} />
      </span>
      <h2 class="text-lg font-bold text-foreground">Link sudah nggak berlaku</h2>
      <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
        Tautan reset password ini sudah kedaluwarsa atau pernah dipakai. Minta tautan baru untuk
        mengatur ulang password kamu.
      </p>
    </div>

    <a
      href="/forget-password"
      class="inline-flex min-h-11 w-full items-center justify-center rounded-full bg-primary px-6 py-3 text-base font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      Minta link baru
    </a>
  </div>
{:else}
  <form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={busy}>
    {#if formError}
      <ErrorBanner id={BANNER_ID} message={formError} />
    {/if}

    <FormField id="reset-password" label="Password baru" error={errors.password} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="password"
          type="password"
          autocomplete="new-password"
          placeholder="Buat password baru"
          bind:value={password}
          invalid={invalid}
          aria-describedby={[describedBy, 'reset-password-strength'].filter(Boolean).join(' ') ||
            undefined}
          disabled={busy}
          required
        />
        <div class="pt-1.5">
          <PasswordStrengthHint password={password} id="reset-password-strength" />
        </div>
      {/snippet}
    </FormField>

    <FormField
      id="reset-confirm-password"
      label="Konfirmasi password baru"
      error={errors.confirmPassword}
      required
    >
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="confirm_password"
          type="password"
          autocomplete="new-password"
          placeholder="Ulangi password baru kamu"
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
        Simpan password baru
      {/if}
    </Button>

    {#if countdown.active}
      <p class="text-center text-xs leading-relaxed text-muted-foreground">
        Terlalu banyak percobaan. Tombol bisa dipakai lagi setelah hitung mundur selesai.
      </p>
    {/if}
  </form>
{/if}
