<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { resendVerification } from '#lib/api/endpoints/auth.ts';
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
    validateEmail,
    type AuthField,
    type AuthFieldErrors
  } from '#lib/shared/validation/auth.ts';

  interface Props {
    initialEmail?: string;
  }

  let { initialEmail = '' }: Props = $props();

  const BANNER_ID = 'resend-error';
  const EMAIL_FIELDS: AuthField[] = ['email'];

  let email = $state(untrack(() => initialEmail));
  let edited = $state(false);
  let errors = $state<AuthFieldErrors>({});
  let formError = $state('');
  let busy = $state(false);
  let sent = $state(false);
  const countdown = createRateLimitCountdown();

  // Prefill dari getMe bisa datang setelah form tampil; jangan timpa input yang sudah diedit user.
  $effect(() => {
    if (!edited && initialEmail) email = initialEmail;
  });

  async function focusEmail(): Promise<void> {
    await tick();
    document.getElementById('resend-email')?.focus();
  }

  async function focusError(): Promise<void> {
    await tick();
    document.getElementById(BANNER_ID)?.focus();
  }

  function handleInput(): void {
    edited = true;
  }

  function resetForm(): void {
    sent = false;
    formError = '';
    errors = {};
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || countdown.active) return;

    formError = '';
    const emailError = validateEmail(email);
    errors = emailError ? { email: emailError } : {};
    if (emailError) {
      await focusEmail();
      return;
    }

    busy = true;
    try {
      await resendVerification(email.trim());
      sent = true;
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
          const mapped = mapValidationError(error, EMAIL_FIELDS);
          errors = mapped.fields;
          const field = firstErrorField(mapped.fields, EMAIL_FIELDS);
          if (field) {
            formError = '';
            await focusEmail();
          } else {
            formError = mapped.general;
            await focusError();
          }
          return;
        }
      }
      formError = unexpectedErrorMessage(error, 'Email verifikasi gagal dikirim ulang. Coba lagi ya.');
      await focusError();
    } finally {
      busy = false;
    }
  }
</script>

{#if sent}
  <div class="space-y-3">
    <div
      class="rounded-2xl border border-primary/20 bg-surface/80 p-4 text-sm leading-relaxed"
      role="status"
      aria-live="polite"
    >
      <p class="font-medium text-foreground">
        Jika email terdaftar dan belum terverifikasi, kami sudah mengirim tautan verifikasi baru.
      </p>
      <p class="mt-1 text-muted-foreground">
        Cek kotak masuk dan folder spam, lalu buka tautan verifikasi yang kamu terima.
      </p>
    </div>

    <button
      type="button"
      class="inline-flex min-h-11 items-center rounded-md px-1 text-sm font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      onclick={resetForm}
    >
      Kirim ke email lain
    </button>
  </div>
{:else}
  <form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={busy}>
    {#if formError}
      <ErrorBanner id={BANNER_ID} message={formError} />
    {/if}

    <FormField id="resend-email" label="Email" error={errors.email} required>
      {#snippet children({ inputId, describedBy, invalid })}
        <Input
          id={inputId}
          name="email"
          type="email"
          autocomplete="email"
          inputmode="email"
          placeholder="nama@email.com"
          bind:value={email}
          oninput={handleInput}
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
        Kirim ulang email verifikasi
      {/if}
    </Button>

    {#if countdown.active}
      <p class="text-center text-xs leading-relaxed text-muted-foreground">
        Terlalu banyak percobaan. Tombol bisa dipakai lagi setelah hitung mundur selesai.
      </p>
    {/if}
  </form>
{/if}
