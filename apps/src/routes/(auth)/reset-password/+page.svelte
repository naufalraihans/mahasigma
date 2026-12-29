<script lang="ts">
  import { page } from '$app/state';
  import AuthCard from '#lib/auth/components/AuthCard.svelte';
  import ResetPasswordForm from '#lib/auth/components/ResetPasswordForm.svelte';
  import { navigateAfterAuth } from '#lib/auth/navigation.ts';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { loginHref } from '#lib/shared/validation/auth.ts';

  const tokenParam = $derived(page.url.searchParams.get('token'));

  async function handleReset(): Promise<void> {
    await navigateAfterAuth(loginHref({ reset: true }));
  }
</script>

<SeoHead
  title="Reset Password | Mahasigma"
  description="Buat password baru untuk akun Mahasigma kamu."
  canonical="https://mahasigma.cloud/reset-password"
/>

<AuthCard
  title="Atur ulang"
  titleAccent="password"
  description="Buat password baru yang kuat untuk akun Mahasigma kamu."
>
  <ResetPasswordForm token={tokenParam} onSuccess={handleReset} />

  {#snippet footer()}
    <p>
      Ingat password?{' '}
      <a
        href={loginHref()}
        class="inline-flex min-h-11 items-center rounded-md px-1 align-middle font-medium text-primary underline underline-offset-4 transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        Kembali ke login
      </a>
    </p>
  {/snippet}
</AuthCard>
