<script lang="ts">
  let { children } = $props();
</script>

<div class="auth-backdrop relative flex min-h-[100dvh] flex-col overflow-hidden">
  <div class="pointer-events-none absolute inset-0" aria-hidden="true">
    <div class="grain-texture absolute inset-0 opacity-70"></div>
    <div class="absolute -left-24 top-[-5rem] h-72 w-72 rounded-full bg-secondary/15 blur-3xl"></div>
    <div class="absolute -right-24 top-1/3 h-80 w-80 rounded-full bg-surface blur-3xl"></div>
    <div class="absolute bottom-[-5rem] left-1/4 h-64 w-64 rounded-full bg-accent/35 blur-3xl"></div>
  </div>

  <main class="relative flex flex-1 items-center justify-center px-4 py-10 sm:px-6 lg:py-14">
    {@render children()}
  </main>
</div>

<style>
  .auth-backdrop {
    background:
      radial-gradient(
        ellipse 90% 60% at 50% 0%,
        color-mix(in srgb, var(--color-surface) 92%, transparent),
        transparent 72%
      ),
      var(--color-background);
  }
</style>
