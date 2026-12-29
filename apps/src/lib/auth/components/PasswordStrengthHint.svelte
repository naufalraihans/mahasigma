<script lang="ts">
  import { passwordStrength } from '#lib/shared/validation/auth.ts';

  interface Props {
    password: string;
    id?: string;
  }

  let { password, id = 'password-strength' }: Props = $props();

  const strength = $derived(passwordStrength(password));
</script>

<div id={id} class="space-y-1.5 rounded-xl bg-surface/70 px-3.5 py-2.5 text-xs leading-relaxed">
  <p class="text-foreground" aria-live="polite">
    <span class="font-medium">Kekuatan password:</span>
    <span class="font-bold"> {strength.label}</span>
    <span class="text-muted-foreground">, {strength.hint}</span>
  </p>
  <ul class="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
    <li class={strength.checks.minLength ? 'text-primary' : undefined}>
      <span aria-hidden="true">{strength.checks.minLength ? '✓' : '•'}</span>
      Minimal 8 karakter
      <span class="sr-only">
        {strength.checks.minLength ? '(terpenuhi)' : '(belum terpenuhi)'}
      </span>
    </li>
    <li class={strength.checks.maxBytes ? 'text-primary' : undefined}>
      <span aria-hidden="true">{strength.checks.maxBytes ? '✓' : '•'}</span>
      Maksimal 72 byte
      <span class="sr-only">
        {strength.checks.maxBytes ? '(terpenuhi)' : '(belum terpenuhi)'}
      </span>
    </li>
  </ul>
</div>
