<script lang="ts">
  import Header from '#lib/public/components/Header.svelte';
  import Footer from '#lib/public/components/Footer.svelte';

  let { children } = $props();
</script>

<Header />
<main class="min-h-screen">
  {@render children()}
</main>
<Footer />
