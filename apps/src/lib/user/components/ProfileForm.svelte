<script lang="ts">
  import { tick, untrack } from 'svelte';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import FormField from '#lib/shared/components/FormField.svelte';
  import Input from '#lib/shared/components/Input.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import { validateProfile, type ProfileFieldErrors } from '#lib/shared/validation/profile.ts';

  interface Props {
    user: { name: string; email: string };
    saving: boolean;
    error: string;
    success: string;
    onSubmit: (name: string) => void | Promise<void>;
  }

  let { user, saving, error, success, onSubmit }: Props = $props();

  let name = $state(untrack(() => user.name));
  let errors = $state<ProfileFieldErrors>({});
  let lastUserName = untrack(() => user.name);

  $effect(() => {
    if (user.name !== lastUserName) {
      lastUserName = user.name;
      name = user.name;
    }
  });

  async function focusField(id: string): Promise<void> {
    await tick();
    document.getElementById(id)?.focus();
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (saving) return;
    errors = validateProfile({ name });
    if (errors.name) {
      await focusField('profile-name');
      return;
    }
    await onSubmit(name.trim());
  }
</script>

<form class="space-y-4" novalidate onsubmit={handleSubmit} aria-busy={saving}>
  {#if error}
    <ErrorBanner id="profile-error" message={error} />
  {/if}
  {#if success}
    <NoticeBanner id="profile-success" tone="success" message={success} />
  {/if}

  <FormField id="profile-email" label="Email" hint="Email tidak dapat diubah dari halaman ini.">
    {#snippet children({ inputId, describedBy })}
      <Input
        id={inputId}
        name="email"
        type="email"
        value={user.email}
        autocomplete="email"
        disabled
        aria-describedby={describedBy}
      />
    {/snippet}
  </FormField>

  <FormField id="profile-name" label="Nama lengkap" error={errors.name} required>
    {#snippet children({ inputId, describedBy, invalid })}
      <Input
        id={inputId}
        name="name"
        type="text"
        autocomplete="name"
        placeholder="Nama kamu"
        bind:value={name}
        invalid={invalid}
        aria-describedby={describedBy}
        disabled={saving}
        required
      />
    {/snippet}
  </FormField>

  <div class="flex flex-wrap items-center gap-3 pt-1">
    <Button type="submit" loading={saving} disabled={saving}>
      {saving ? 'Menyimpan…' : 'Simpan perubahan'}
    </Button>
    <p class="text-xs leading-relaxed text-muted-foreground">
      Perubahan nama langsung terlihat di seluruh area akun.
    </p>
  </div>
</form>
