<script lang="ts">
    // QueueRing shows how many problems of today's queue are done.
    let { done, size, diameter = 52 }: { done: number; size: number; diameter?: number } = $props();

    const stroke = $derived(diameter > 30 ? 4 : 3);
    const radius = $derived((diameter - stroke) / 2);
    const length = $derived(2 * Math.PI * radius);
    const part = $derived(size > 0 ? Math.min(1, done / size) : 0);
</script>

<span
    class="relative inline-flex flex-none items-center justify-center"
    style="width: {diameter}px; height: {diameter}px"
    role="img"
    aria-label={`${done} of ${size} done today`}
    data-testid="queue-ring"
>
    <svg width={diameter} height={diameter} class="-rotate-90" aria-hidden="true">
        <circle cx={diameter / 2} cy={diameter / 2} r={radius} fill="none" stroke-width={stroke} class="stroke-muted" />
        <circle
            cx={diameter / 2}
            cy={diameter / 2}
            r={radius}
            fill="none"
            stroke-width={stroke}
            stroke-linecap="round"
            class="stroke-primary transition-[stroke-dashoffset] duration-500"
            stroke-dasharray={length}
            stroke-dashoffset={length * (1 - part)}
        />
    </svg>
    {#if diameter > 30}
        <span class="absolute text-[13px] font-semibold tabular-nums">{done} / {size}</span>
    {/if}
</span>
