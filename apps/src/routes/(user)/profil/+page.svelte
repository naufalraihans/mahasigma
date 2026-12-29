<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { ApiError } from '#lib/api/errors.ts';
  import { changePassword, updateProfile } from '#lib/api/endpoints/user.ts';
  import type { User } from '#lib/api/types.ts';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { loginHref } from '#lib/shared/validation/auth.ts';
  import { reset, setUser } from '#lib/stores/session.svelte.ts';
  import ChangePasswordForm from '#lib/user/components/ChangePasswordForm.svelte';
  import ProfileForm from '#lib/user/components/ProfileForm.svelte';
  import { apiErrorMessage, fieldErrorMessage } from '#lib/user/errors.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  let profile = $state<User>(untrack(() => data.profile));
  let profileSaving = $state(false);
  let profileError = $state('');
  let profileSuccess = $state('');

  let passwordSaving = $state(false);
  let passwordError = $state('');
  let passwordSuccess = $state('');

  async function handleProfileSubmit(name: string): Promise<void> {
    profileSaving = true;
    profileError = '';
    profileSuccess = '';
    try {
      const updated = await updateProfile({ name });
      profile = updated;
      setUser(updated);
      profileSuccess = 'Profil berhasil diperbarui.';
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        reset();
        await goto(loginHref({ next: '/profil' }), { replace: true });
        return;
      }
      if (error instanceof ApiError && error.status === 422) {
        profileError =
          fieldErrorMessage(error, 'name') ?? apiErrorMessage(error, 'Ada isian yang belum benar.');
        return;
      }
      profileError = apiErrorMessage(error, 'Gagal menyimpan profil. Coba lagi ya.');
    } finally {
      profileSaving = false;
    }
  }

  async function handlePasswordSubmit(values: {
    currentPassword: string;
    newPassword: string;
  }): Promise<void> {
    passwordSaving = true;
    passwordError = '';
    passwordSuccess = '';
    try {
      await changePassword({
        current_password: values.currentPassword,
        new_password: values.newPassword
      });
      // Backend menghapus session saat ini; bersihkan store + marker lalu arahkan ke login.
      passwordSuccess = 'Password berhasil diubah. Mengarahkan ke halaman masuk…';
      reset();
      await tick();
      await goto(loginHref({ reset: true, email: profile.email }), { replace: true });
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        reset();
        await goto(loginHref({ next: '/profil' }), { replace: true });
        return;
      }
      if (error instanceof ApiError && error.status === 400) {
        passwordError = error.message.trim() || 'Password saat ini salah.';
        return;
      }
      if (error instanceof ApiError && error.status === 422) {
        passwordError =
          fieldErrorMessage(error, 'new_password') ??
          fieldErrorMessage(error, 'current_password') ??
          apiErrorMessage(error, 'Ada isian yang belum benar.');
        return;
      }
      passwordError = apiErrorMessage(error, 'Gagal mengganti password. Coba lagi ya.');
    } finally {
      passwordSaving = false;
    }
  }

  const CARD =
    'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)] sm:p-6';
</script>

<SeoHead
  title="Profil Akun | Mahasigma"
  description="Kelola nama dan password akun Mahasigma kamu."
/>

<PageHeader
  title="Profil"
  titleAccent="akunmu."
  description="Perbarui data profil dan keamanan akun Mahasigma kamu."
/>

<div class="mt-8 grid gap-6 xl:grid-cols-2">
  <section class={CARD} aria-labelledby="profile-form-heading">
    <p class="text-label text-muted-foreground">Data diri</p>
    <h2 id="profile-form-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
      Informasi profil
    </h2>
    <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
      Nama yang kamu pakai di sertifikat dan tampilan akun. Email terikat ke akun dan tidak dapat
      diubah dari sini.
    </p>
    <div class="mt-5">
      <ProfileForm
        user={profile}
        saving={profileSaving}
        error={profileError}
        success={profileSuccess}
        onSubmit={handleProfileSubmit}
      />
    </div>
  </section>

  <section class={CARD} aria-labelledby="password-form-heading">
    <p class="text-label text-muted-foreground">Keamanan</p>
    <h2 id="password-form-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
      Ganti password
    </h2>
    <p class="mt-1.5 text-sm leading-relaxed text-muted-foreground">
      Gunakan password baru minimal 8 karakter dan maksimal 72 byte. Setelah berhasil, kamu akan
      diminta masuk lagi.
    </p>
    <div class="mt-5">
      <ChangePasswordForm
        saving={passwordSaving}
        error={passwordError}
        success={passwordSuccess}
        onSubmit={handlePasswordSubmit}
      />
    </div>
  </section>
</div>
