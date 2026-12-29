<script lang="ts">
  import type { Snippet } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { logout } from '#lib/api/endpoints/auth.ts';
  import { reset, session } from '#lib/stores/session.svelte.ts';
  import UserShell from '#lib/user/components/UserShell.svelte';
  import { userNavKey } from '#lib/user/nav.ts';
  import type { LayoutData } from './$types';

  interface Props {
    data: LayoutData;
    children: Snippet;
  }

  let { data, children }: Props = $props();

  const user = $derived(session.user ?? data.user);
  const activeNav = $derived(userNavKey(page.url.pathname));

  async function handleLogout(): Promise<void> {
    try {
      await logout();
    } catch {
      // Sesi mungkin sudah tidak valid di server; state lokal tetap dibersihkan.
    }
    reset();
    await goto('/', { replace: true });
  }
</script>

{#if user}
  <UserShell {user} {activeNav} onLogout={handleLogout}>
    {@render children()}
  </UserShell>
{/if}
