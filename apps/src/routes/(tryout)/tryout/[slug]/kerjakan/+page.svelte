<script lang="ts">
  import KerjakanEngine from '#lib/user/components/KerjakanEngine.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
</script>

<div class="mx-auto w-full max-w-7xl px-4 py-8 sm:px-6 lg:px-8 lg:py-10">
  {#key data.attempt.id}
    <KerjakanEngine attempt={data.attempt} slug={data.slug} />
  {/key}
</div>
