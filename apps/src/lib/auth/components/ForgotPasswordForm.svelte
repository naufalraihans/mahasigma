<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { MailCheck } from 'lucide-svelte';
  import { forgotPassword } from '#lib/api/endpoints/auth.ts';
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

  const BANNER_ID = 'forgot-error';
  let email = $state(untrack(() => initialEmail));
  let errors = $state<AuthFieldErrors>({});
  let formError = $state('');
  let busy = $state(false);
  let sent = $state(false);
  const countdown = createRateLimitCountdown();

  let lastInitialEmail = untrack(() => initialEmail);
  $effect(() => {
    if (initialEmail !== lastInitialEmail) {
      lastInitialEmail = initialEmail;
      if (!sent) email = initialEmail;
    }
  });

  async function focusEmail(): Promise<void> {
    await tick();
    document.getElementById('forgot-email')?.focus();
  }

  async function focusError(): Promise<void> {
    await tick();
    document.getElementById(BANNER_ID)?.focus();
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
      await forgotPassword(email.trim());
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
          const mapped = mapValidationError(error, ['email'] as AuthField[]);
          errors = mapped.fields;
          const field = firstErrorField(mapped.fields, ['email']);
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
      formError = unexpectedErrorMessage(error, 'Permintaan gagal dikirim. Coba lagi ya.');
      await focusError();
    } finally {
      busy = false;
    }
  }
</script>

{#if sent}
  <div class="space-y-4">
    <div
      class="rounded-2xl border border-primary/20 bg-surface/80 p-4 text-center sm:p-5"
      role="status"
      aria-live="polite"
    >
      <span
        class="mx-auto mb-3 flex size-11 items-center justify-center rounded-full bg-primary text-primary-foreground"
        aria-hidden="true"
      >
        <MailCheck size={22} />
      </span>
      <h2 class="text-lg font-bold text-foreground">Cek email kamu</h2>
      <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
        Jika email terdaftar, kami sudah mengirim tautan reset password. Cek kotak masuk dan folder
        spam.
      </p>
    </div>

    <Button type="button" variant="outline" class="w-full" onclick={resetForm}>
      Kirim ke email lain
    </Button>
  </div>
{:else}
  <form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={busy}>
    {#if formError}
      <ErrorBanner id={BANNER_ID} message={formError} />
    {/if}

    <FormField
      id="forgot-email"
      label="Email"
      hint="Pakai email yang terdaftar di akun Mahasigma kamu."
      error={errors.email}
      required
    >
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

    <Button type="submit" class="w-full" loading={busy} disabled={countdown.active}>
      {#if countdown.active}
        Coba lagi dalam {countdown.remaining} detik
      {:else}
        Kirim tautan reset
      {/if}
    </Button>

    {#if countdown.active}
      <p class="text-center text-xs leading-relaxed text-muted-foreground">
        Terlalu banyak percobaan. Tombol bisa dipakai lagi setelah hitung mundur selesai.
      </p>
    {/if}
  </form>
{/if}
