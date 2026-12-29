<script lang="ts">
  export type NavigatorItem = {
    id: number;
    answered: boolean;
    doubtful: boolean;
  };

  interface Props {
    items: NavigatorItem[];
    currentIndex: number;
    onSelect: (index: number) => void;
    disabled?: boolean;
  }

  let { items, currentIndex, onSelect, disabled = false }: Props = $props();

  const BASE_BUTTON =
    'relative flex h-11 w-full items-center justify-center rounded-lg border text-sm font-bold tabular-nums transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
</script>

<div>
  <div class="grid grid-cols-5 gap-2">
    {#each items as item, index (item.id)}
      {@const isCurrent = index === currentIndex}
      {@const statusText = `${item.answered ? 'terjawab' : 'belum dijawab'}${item.doubtful ? ', ditandai ragu-ragu' : ''}${isCurrent ? ', soal aktif' : ''}`}
      <button
        type="button"
        aria-label={`Soal ${index + 1}, ${statusText}`}
        aria-current={isCurrent ? 'true' : undefined}
        {disabled}
        onclick={() => onSelect(index)}
        class={`${BASE_BUTTON} ${
          item.answered
            ? `border-primary bg-primary text-primary-foreground hover:bg-primary-hover ${item.doubtful ? 'border-2 border-dashed' : ''}`
            : `bg-card text-foreground hover:bg-surface ${item.doubtful ? 'border-2 border-dashed border-secondary-strong' : 'border-input'}`
        } ${isCurrent ? 'ring-2 ring-primary ring-offset-2 ring-offset-card' : ''}`}
      >
        {index + 1}
        {#if item.doubtful}
          <span
            class="absolute -top-1 -right-1 flex size-4 items-center justify-center rounded-full bg-accent text-[10px] font-bold leading-none text-accent-foreground"
            aria-hidden="true"
          >
            ?
          </span>
        {/if}
      </button>
    {/each}
  </div>

  <ul class="mt-4 flex flex-wrap gap-x-4 gap-y-2 text-xs text-muted-foreground" aria-label="Keterangan status soal">
    <li class="flex items-center gap-1.5">
      <span class="size-3 shrink-0 rounded border border-primary bg-primary" aria-hidden="true"></span>
      Terjawab
    </li>
    <li class="flex items-center gap-1.5">
      <span class="size-3 shrink-0 rounded border border-input bg-card" aria-hidden="true"></span>
      Belum dijawab
    </li>
    <li class="flex items-center gap-1.5">
      <span
        class="flex size-3 shrink-0 items-center justify-center rounded border border-dashed border-secondary-strong text-[9px] font-bold leading-none"
        aria-hidden="true"
      >
        ?
      </span>
      Ragu-ragu
    </li>
  </ul>
</div>
