<script lang="ts">
  import type { Snippet } from 'svelte';
  import AdminShell from '#lib/admin/components/AdminShell.svelte';
  import type { LayoutData } from './$types';

  interface Props {
    data: LayoutData;
    children: Snippet;
  }

  let { data, children }: Props = $props();
</script>

<AdminShell user={data.user}>
  {@render children()}
</AdminShell>
