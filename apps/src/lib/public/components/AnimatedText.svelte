<script lang="ts">
  import { DELAY } from '#lib/shared/motion/transitions.ts';

  interface Props {
    text: string;
    delay?: number;
    class?: string;
  }

  let { text, delay = 0, class: className = '' }: Props = $props();

  // Pecah per kata supaya huruf tidak pernah patah di tengah kata saat wrap.
  const words = $derived.by(() => {
    let index = 0;
    return text.split(' ').map((word) => ({
      chars: Array.from(word).map((char) => ({ char, index: index++ }))
    }));
  });
</script>

<span class={className}>
  <span class="sr-only">{text}</span>
  <span aria-hidden="true">
    {#each words as word, wordIndex}
      {#if wordIndex > 0}{' '}{/if}
      <span class="inline-block whitespace-nowrap">
        {#each word.chars as item (item.index)}
          <span
            class="char-animate inline-block"
            style={`--char-delay: ${delay + item.index * DELAY.char}s`}>{item.char}</span
          >
        {/each}
      </span>
    {/each}
  </span>
</span>

<style>
  @media (prefers-reduced-motion: no-preference) {
    .char-animate {
      opacity: 0;
      animation: landing-char-in 0.5s var(--ease-main) both;
      animation-delay: var(--char-delay, 0s);
    }
  }

  @keyframes landing-char-in {
    from {
      opacity: 0;
      transform: translateY(20px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
</style>
