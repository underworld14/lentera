<script lang="ts">
    import type { Difficulty } from '@/types/practice';

    // DifficultyChip shows the difficulty with one, two or three bars.
    let { difficulty }: { difficulty: Difficulty } = $props();

    const level = $derived(difficulty === 'Easy' ? 1 : difficulty === 'Medium' ? 2 : 3);
</script>

<span
    class="inline-flex h-6 flex-none items-center gap-1.5 rounded-md bg-muted px-2 text-xs text-muted-foreground"
    data-testid="difficulty"
>
    <span class="flex h-2.5 items-end gap-px" aria-hidden="true">
        {#each [1, 2, 3] as bar (bar)}
            <span
                class={bar <= level ? 'w-[3px] rounded-[1px] bg-foreground' : 'w-[3px] rounded-[1px] bg-foreground/25'}
                style:height={`${4 + bar * 2}px`}
            ></span>
        {/each}
    </span>
    {difficulty}
</span>
