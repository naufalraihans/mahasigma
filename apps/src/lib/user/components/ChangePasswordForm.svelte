<script lang="ts">
  import { tick } from 'svelte';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import FormField from '#lib/shared/components/FormField.svelte';
  import Input from '#lib/shared/components/Input.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import {
    validateChangePassword,
    type ChangePasswordFieldErrors
  } from '#lib/shared/validation/profile.ts';

  interface Props {
    saving: boolean;
    error: string;
    success: string;
    onSubmit: (values: { currentPassword: string; newPassword: string }) => void | Promise<void>;
  }

  let { saving, error, success, onSubmit }: Props = $props();

  const FIELD_ORDER = ['currentPassword', 'newPassword', 'confirmPassword'] as const;
  const FIELD_IDS: Record<(typeof FIELD_ORDER)[number], string> = {
    currentPassword: 'change-current-password',
    newPassword: 'change-new-password',
    confirmPassword: 'change-confirm-password'
  };

  let currentPassword = $state('');
  let newPassword = $state('');
  let confirmPassword = $state('');
  let errors = $state<ChangePasswordFieldErrors>({});

  async function focusField(field: (typeof FIELD_ORDER)[number]): Promise<void> {
    await tick();
    document.getElementById(FIELD_IDS[field])?.focus();
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (saving) return;
    errors = validateChangePassword({ currentPassword, newPassword, confirmPassword });
    const firstInvalid = FIELD_ORDER.find((field) => errors[field]);
    if (firstInvalid) {
      await focusField(firstInvalid);
      return;
    }
    await onSubmit({ currentPassword, newPassword });
  }
</script>

<form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={saving}>
  {#if error}
    <ErrorBanner id="change-password-error" message={error} />
  {/if}
  {#if success}
    <NoticeBanner id="change-password-success" tone="success" message={success} />
  {/if}

  <FormField id="change-current-password" label="Password saat ini" error={errors.currentPassword} required>
    {#snippet children({ inputId, describedBy, invalid })}
      <Input
        id={inputId}
        name="current_password"
        type="password"
        autocomplete="current-password"
        placeholder="Masukkan password saat ini"
        bind:value={currentPassword}
        invalid={invalid}
        aria-describedby={describedBy}
        disabled={saving}
        required
      />
    {/snippet}
  </FormField>

  <FormField
    id="change-new-password"
    label="Password baru"
    hint="Minimal 8 karakter dan maksimal 72 byte."
    error={errors.newPassword}
    required
  >
    {#snippet children({ inputId, describedBy, invalid })}
      <Input
        id={inputId}
        name="new_password"
        type="password"
        autocomplete="new-password"
        placeholder="Buat password baru"
        bind:value={newPassword}
        invalid={invalid}
        aria-describedby={describedBy}
        disabled={saving}
        required
      />
    {/snippet}
  </FormField>

  <FormField
    id="change-confirm-password"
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
        placeholder="Ulangi password baru"
        bind:value={confirmPassword}
        invalid={invalid}
        aria-describedby={describedBy}
        disabled={saving}
        required
      />
    {/snippet}
  </FormField>

  <div class="flex flex-wrap items-center gap-3 pt-1">
    <Button type="submit" loading={saving} disabled={saving}>
      {saving ? 'Menyimpan…' : 'Ganti password'}
    </Button>
    <p class="text-xs leading-relaxed text-muted-foreground">
      Setelah password diganti, kamu perlu masuk lagi dengan password baru.
    </p>
  </div>
</form>
