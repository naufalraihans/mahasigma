<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { refreshAll } from '$app/navigation';
  import { page } from '$app/state';
  import { getMe } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import type { User } from '#lib/api/types.ts';
  import AuthCard from '#lib/auth/components/AuthCard.svelte';
  import LoginForm from '#lib/auth/components/LoginForm.svelte';
  import { googleAuthErrorMessage, unexpectedErrorMessage } from '#lib/auth/errors.ts';
  import { navigateAfterAuth } from '#lib/auth/navigation.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import {
    registerHref,
    safeNext,
    verifyEmailHref
  } from '#lib/shared/validation/auth.ts';
  import { reset as resetSession, setUser } from '#lib/stores/session.svelte.ts';

  type GooglePhase = 'idle' | 'checking' | 'success' | 'error';

  const emailParam = $derived(page.url.searchParams.get('email') ?? '');
  const nextParam = $derived(page.url.searchParams.get('next'));
  const resetNotice = $derived(page.url.searchParams.get('reset') === '1');
  const googleSuccess = $derived(page.url.searchParams.get('google') === '1');
  const googleErrorCode = $derived(page.url.searchParams.get('google_error'));
  const googleErrorMessage = $derived(
    googleErrorCode ? googleAuthErrorMessage(googleErrorCode) : ''
  );

  let googlePhase = $state<GooglePhase>(
    page.url.searchParams.get('google') === '1' ? 'checking' : 'idle'
  );
  let googleSessionError = $state('');

  // Satu kali pemeriksaan sesi saat mount: valid -> tujuan aman, belum verifikasi -> halaman verifikasi.
  onMount(() => {
    let active = true;

    void (async () => {
      let me: User;
      try {
        me = await getMe();
      } catch (error) {
        if (!active) return;
        if (error instanceof ApiError && error.status === 401) {
          resetSession();
          if (googleSuccess) {
            googlePhase = 'error';
            googleSessionError = 'Sesi Google belum terbentuk. Coba lagi.';
          }
        } else if (googleSuccess) {
          googlePhase = 'error';
          googleSessionError = unexpectedErrorMessage(
            error,
            'Sesi Google belum terbentuk. Coba lagi.'
          );
        }
        return;
      }
      if (!active) return;

      setUser(me);
      if (googleSuccess) {
        googlePhase = 'success';
        await tick();
      }

      try {
        if (me.email_verified_at) {
          await navigateAfterAuth(safeNext(nextParam), { replace: true });
        } else {
          await navigateAfterAuth(verifyEmailHref({ email: me.email, next: nextParam }), {
            replace: true
          });
        }
      } catch (error) {
        if (!active) return;
        googlePhase = 'error';
        googleSessionError = unexpectedErrorMessage(
          error,
          'Gagal membuka halaman tujuan. Coba lagi ya.'
        );
      }
    })();

    return () => {
      active = false;
    };
  });

  async function handleLoginSuccess(user: User): Promise<void> {
    // setUser menyetel status authed dan cookie penanda hanya untuk user terverifikasi.
    setUser(user);
    try {
      await refreshAll();
    } catch {
      // Refresh load bukan syarat login berhasil; tetap lanjut ke tujuan.
    }
    if (user.email_verified_at) {
      await navigateAfterAuth(safeNext(nextParam));
    } else {
      await navigateAfterAuth(verifyEmailHref({ email: user.email, next: nextParam }));
    }
  }
</script>

<SeoHead
  title="Masuk ke Akun | Mahasigma"
  description="Masuk ke akun Mahasigma untuk melanjutkan belajar dan tryout SNBT-UTBK."
  canonical="https://mahasigma.cloud/login"
/>

<AuthCard
  title="Masuk ke"
  titleAccent="Mahasigma"
  description="Lanjutkan belajar dan tryout SNBT-UTBK dari titik terakhir kamu."
>
  {#if resetNotice}
    <div class="mb-5">
      <NoticeBanner
        tone="success"
        message="Password berhasil direset. Silakan masuk dengan password baru."
      />
    </div>
  {/if}

  {#if googleErrorMessage}
    <div class="mb-5">
      <ErrorBanner id="login-google-error" message={googleErrorMessage} />
    </div>
  {:else if googleSuccess && googlePhase === 'checking'}
    <div class="mb-5">
      <NoticeBanner
        id="login-google-checking"
        tone="info"
        message="Memeriksa sesi Google…"
      />
    </div>
  {:else if googleSuccess && googlePhase === 'error' && googleSessionError}
    <div class="mb-5">
      <ErrorBanner id="login-google-session-error" message={googleSessionError} />
    </div>
  {:else if googleSuccess && googlePhase === 'success'}
    <div class="mb-5">
      <NoticeBanner
        id="login-google-success"
        tone="success"
        message="Masuk dengan Google berhasil, mengalihkan…"
      />
    </div>
  {:else if googleSuccess && googleSessionError}
    <div class="mb-5">
      <ErrorBanner id="login-google-session-error" message={googleSessionError} />
    </div>
  {/if}

  <LoginForm initialEmail={emailParam} next={nextParam} onSuccess={handleLoginSuccess} />

  {#snippet footer()}
    <p>
      Belum punya akun?{' '}
      <a
        href={registerHref({ email: emailParam, next: nextParam })}
        class="inline-flex min-h-11 items-center rounded-md px-1 align-middle font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        Daftar gratis
      </a>
    </p>
  {/snippet}
</AuthCard>
