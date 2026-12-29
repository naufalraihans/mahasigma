<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { getMe } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import type { User } from '#lib/api/types.ts';
  import AuthCard from '#lib/auth/components/AuthCard.svelte';
  import RegisterForm from '#lib/auth/components/RegisterForm.svelte';
  import { navigateAfterAuth } from '#lib/auth/navigation.ts';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import {
    forgetPasswordHref,
    loginHref,
    verifyEmailHref
  } from '#lib/shared/validation/auth.ts';
  import { reset as resetSession, setUser } from '#lib/stores/session.svelte.ts';

  const emailParam = $derived(page.url.searchParams.get('email') ?? '');
  const nextParam = $derived(page.url.searchParams.get('next'));

  // Jika sesi sudah ada: verified -> /dashboard, belum verifikasi -> halaman verifikasi.
  onMount(() => {
    let active = true;
    void (async () => {
      let me: User;
      try {
        me = await getMe();
      } catch (error) {
        if (active && error instanceof ApiError && error.status === 401) resetSession();
        return;
      }
      if (!active) return;
      setUser(me);
      if (me.email_verified_at) {
        await navigateAfterAuth('/dashboard', { replace: true });
      } else {
        await navigateAfterAuth(verifyEmailHref({ email: me.email, next: nextParam }), {
          replace: true
        });
      }
    })();
    return () => {
      active = false;
    };
  });

  async function handleRegistered(user: User): Promise<void> {
    // Register tidak membuat session; jangan set user/marker. Arahkan ke verifikasi email.
    await navigateAfterAuth(verifyEmailHref({ email: user.email, next: nextParam }));
  }
</script>

<SeoHead
  title="Daftar Akun | Mahasigma"
  description="Buat akun gratis Mahasigma untuk mulai belajar dan tryout SNBT-UTBK."
  canonical="https://mahasigma.cloud/register"
/>

<AuthCard
  title="Daftar ke"
  titleAccent="Mahasigma"
  description="Buat akun gratis, verifikasi email, lalu mulai belajar dan tryout SNBT-UTBK."
>
  <RegisterForm initialEmail={emailParam} next={nextParam} onSuccess={handleRegistered} />

  {#snippet footer()}
    <div class="flex flex-col items-center gap-0.5">
      <p>
        Sudah punya akun?{' '}
        <a
          href={loginHref({ email: emailParam, next: nextParam })}
          class="inline-flex min-h-11 items-center rounded-md px-1 align-middle font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Masuk
        </a>
      </p>
      <p>
        <a
          href={forgetPasswordHref({ email: emailParam })}
          class="inline-flex min-h-11 items-center rounded-md px-1 font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Lupa password?
        </a>
      </p>
    </div>
  {/snippet}
</AuthCard>
