<script lang="ts">
  import { untrack } from 'svelte';
  import { CircleAlert, CircleCheck, MailCheck } from 'lucide-svelte';
  import { getMe, verifyEmail } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import { createRateLimitCountdown } from '#lib/auth/countdown.svelte.ts';
  import { rateLimitMessage, unexpectedErrorMessage } from '#lib/auth/errors.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import { hasToken, loginHref } from '#lib/shared/validation/auth.ts';
  import ResendVerificationForm from './ResendVerificationForm.svelte';

  interface Props {
    token?: string | null;
    initialEmail?: string;
    next?: string | null;
    onVerified?: () => void | Promise<void>;
  }

  let { token = null, initialEmail = '', next = null, onVerified }: Props = $props();

  type VerifyPhase = 'verifying' | 'success' | 'invalid' | 'error' | 'missing';

  const BANNER_ID = 'verify-error';

  let phase = $state<VerifyPhase>(
    untrack(() => (hasToken(token) ? 'verifying' : 'missing'))
  );
  let verifyError = $state('');
  let emailPrefill = $state(untrack(() => initialEmail));
  const verifyCountdown = createRateLimitCountdown();

  // Guard double-call: satu token hanya auto-verify sekali; retry hanya lewat tombol manual.
  let attemptedToken: string | null = null;
  let prefillRequested = false;
  let disposed = false;

  const loginTarget = $derived(loginHref({ email: initialEmail, next }));

  $effect(() => {
    return () => {
      disposed = true;
    };
  });

  $effect(() => {
    const rawToken = token;
    if (!hasToken(rawToken)) {
      if (phase === 'verifying') phase = 'missing';
      return;
    }
    if (attemptedToken === rawToken) return;
    attemptedToken = rawToken;
    void runVerify(rawToken);
  });

  // Prefill email resend dari session (bila ada) ketika query email kosong.
  $effect(() => {
    if (prefillRequested || emailPrefill) return;
    if (phase !== 'missing' && phase !== 'invalid') return;
    prefillRequested = true;
    void loadEmailPrefill();
  });

  async function loadEmailPrefill(): Promise<void> {
    try {
      const me = await getMe();
      if (!disposed && !emailPrefill) emailPrefill = me.email;
    } catch {
      // Anon atau gagal: biarkan field email kosong untuk diisi manual.
    }
  }

  async function runVerify(rawToken: string): Promise<void> {
    if (verifyCountdown.active) return;
    phase = 'verifying';
    verifyError = '';
    try {
      await verifyEmail(rawToken);
      if (disposed) return;
      phase = 'success';
      try {
        await onVerified?.();
      } catch {
        // Sinkronisasi session opsional; verifikasi email tetap sukses.
      }
    } catch (error) {
      if (disposed) return;
      if (error instanceof ApiError) {
        if (error.status === 400 || error.status === 422) {
          phase = 'invalid';
          return;
        }
        if (error.status === 429) {
          verifyError = rateLimitMessage(error);
          verifyCountdown.start();
          phase = 'error';
          return;
        }
      }
      verifyError = unexpectedErrorMessage(error, 'Verifikasi email gagal. Coba lagi ya.');
      phase = 'error';
    }
  }
</script>

{#if phase === 'verifying'}
  <div class="flex flex-col items-center gap-3 py-6 text-center" role="status" aria-live="polite">
    <span
      class="size-10 animate-spin rounded-full border-[3px] border-primary/25 border-t-primary"
      aria-hidden="true"
    ></span>
    <p class="text-sm font-medium text-foreground">Memverifikasi email kamu...</p>
    <p class="text-xs leading-relaxed text-muted-foreground">
      Mohon tunggu sebentar dan jangan tutup halaman ini.
    </p>
  </div>
{:else if phase === 'success'}
  <div class="space-y-5 text-center">
    <span
      class="mx-auto flex size-14 items-center justify-center rounded-full bg-surface text-primary"
      aria-hidden="true"
    >
      <CircleCheck size={30} />
    </span>
    <div role="status" aria-live="polite">
      <h2 class="text-xl font-bold text-foreground">Email berhasil diverifikasi</h2>
      <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
        Akun kamu sudah aktif. Sekarang kamu bisa masuk dan mulai belajar di Mahasigma.
      </p>
    </div>
    <a
      href={loginTarget}
      class="inline-flex min-h-11 w-full items-center justify-center rounded-full bg-primary px-6 py-3 text-base font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      Masuk ke akun
    </a>
  </div>
{:else if phase === 'invalid'}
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
      <h2 class="text-lg font-bold text-foreground">Link sudah tidak berlaku</h2>
      <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
        Tautan verifikasi ini sudah kedaluwarsa atau pernah dipakai. Kirim ulang email verifikasi
        untuk mendapatkan tautan baru.
      </p>
    </div>

    <ResendVerificationForm initialEmail={emailPrefill} />
  </div>
{:else if phase === 'missing'}
  <div class="space-y-5">
    <div class="text-center">
      <span
        class="mx-auto mb-3 flex size-14 items-center justify-center rounded-full bg-surface text-primary"
        aria-hidden="true"
      >
        <MailCheck size={28} />
      </span>
      <h2 class="text-xl font-bold text-foreground">Cek email kamu</h2>
      <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
        Kami sudah mengirim tautan verifikasi ke email yang kamu daftarkan. Buka tautan itu untuk
        mengaktifkan akun. Belum menerima email? Kirim ulang di bawah.
      </p>
    </div>

    <ResendVerificationForm initialEmail={emailPrefill} />
  </div>
{:else}
  <div class="space-y-4">
    <ErrorBanner id={BANNER_ID} message={verifyError} />
    <Button
      type="button"
      class="w-full"
      disabled={verifyCountdown.active}
      onclick={() => {
        if (hasToken(token)) void runVerify(token);
      }}
    >
      {#if verifyCountdown.active}
        Coba lagi dalam {verifyCountdown.remaining} detik
      {:else}
        Coba verifikasi lagi
      {/if}
    </Button>
  </div>
{/if}
