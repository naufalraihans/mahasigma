<script lang="ts">
  import { page } from '$app/state';
  import AuthCard from '#lib/auth/components/AuthCard.svelte';
  import ForgotPasswordForm from '#lib/auth/components/ForgotPasswordForm.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { loginHref } from '#lib/shared/validation/auth.ts';

  const emailParam = $derived(page.url.searchParams.get('email') ?? '');
  const nextParam = $derived(page.url.searchParams.get('next'));
</script>

<SeoHead
  title="Lupa Password | Mahasigma"
  description="Minta tautan untuk mengatur ulang password akun Mahasigma kamu."
  canonical="https://mahasigma.cloud/forget-password"
/>

<AuthCard
  title="Lupa"
  titleAccent="password?"
  description="Masukkan email akun kamu. Kalau terdaftar, kami kirim tautan untuk mengatur ulang password."
>
  <ForgotPasswordForm initialEmail={emailParam} />

  {#snippet footer()}
    <p>
      Ingat password?{' '}
      <a
        href={loginHref({ email: emailParam, next: nextParam })}
        class="inline-flex min-h-11 items-center rounded-md px-1 align-middle font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        Kembali ke login
      </a>
    </p>
  {/snippet}
</AuthCard>
