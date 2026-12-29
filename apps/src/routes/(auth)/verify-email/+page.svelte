<script lang="ts">
  import { refreshAll } from '$app/navigation';
  import { page } from '$app/state';
  import { getMe } from '#lib/api/endpoints/auth.ts';
  import AuthCard from '#lib/auth/components/AuthCard.svelte';
  import VerifyEmailPanel from '#lib/auth/components/VerifyEmailPanel.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import {
    loginHref,
    registerHref
  } from '#lib/shared/validation/auth.ts';
  import { setUser } from '#lib/stores/session.svelte.ts';

  const tokenParam = $derived(page.url.searchParams.get('token'));
  const emailParam = $derived(page.url.searchParams.get('email') ?? '');
  const nextParam = $derived(page.url.searchParams.get('next'));

  async function handleVerified(): Promise<void> {
    // Bila browser punya session user yang sama, backend sudah menandai emailVerified.
    // Sinkronkan store + cookie penanda (lewat setUser) lalu refresh load aktif.
    try {
      const me = await getMe();
      if (me.email_verified_at) {
        setUser(me);
        await refreshAll();
      }
    } catch {
      // Anon atau gagal jaringan: bukan error; verifikasi email tetap sukses.
    }
  }
</script>

<SeoHead
  title="Verifikasi Email | Mahasigma"
  description="Verifikasi alamat email akun Mahasigma kamu untuk mengaktifkan akun."
  canonical="https://mahasigma.cloud/verify-email"
/>

<AuthCard
  title="Verifikasi"
  titleAccent="email"
  description="Aktifkan akun Mahasigma dengan membuka tautan verifikasi yang kami kirim ke email kamu."
>
  <VerifyEmailPanel
    token={tokenParam}
    initialEmail={emailParam}
    next={nextParam}
    onVerified={handleVerified}
  />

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
        Belum punya akun?{' '}
        <a
          href={registerHref({ email: emailParam, next: nextParam })}
          class="inline-flex min-h-11 items-center rounded-md px-1 align-middle font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Daftar
        </a>
      </p>
    </div>
  {/snippet}
</AuthCard>
