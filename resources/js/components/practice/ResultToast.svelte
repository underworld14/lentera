<script lang="ts">
    import { X } from '@lucide/svelte';
    import { onMount } from 'svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { cn } from '@/lib/utils';
    import { conceptName, formatRating, type PracticeResult } from '@/types/practice';

    // ResultToast shows the result of the last practice submit at the top of
    // the editor. It closes after a few seconds.
    let { result, onclose }: { result: PracticeResult; onclose: () => void } = $props();

    const seconds = 6;
    const change = $derived(Math.round(result.after) - Math.round(result.before));

    onMount(() => {
        const timer = setTimeout(onclose, seconds * 1000);
        return () => clearTimeout(timer);
    });

    function reviewText(nextReview: string | null): string {
        if (!nextReview) return '';
        const days = Math.round((new Date(nextReview).getTime() - Date.now()) / 86_400_000);
        if (days <= 1) return 'review tomorrow';
        return `review in ${days} days`;
    }

    const detail = $derived.by(() => {
        const parts: string[] = [];
        if (result.rated) {
            parts.push(`${conceptName(result.concept)} ${formatRating(result.before)} → ${formatRating(result.after)}`);
        } else {
            parts.push('Not rated. You tried this problem today.');
        }
        const review = reviewText(result.nextReview);
        if (review) parts.push(review);
        return parts.join(' · ');
    });
</script>

<div
    class="absolute inset-x-3 top-3 z-30 overflow-hidden rounded-xl border bg-card shadow-lg sm:right-auto sm:left-10 sm:w-[520px]"
    role="status"
    aria-live="polite"
    data-testid="result-toast"
>
    <div class="flex items-center gap-3 px-4 py-3.5">
        <span class="max-sm:hidden"><LanternMascot width={40} mood={result.passed ? 'happy' : 'sad'} /></span>
        <div class="min-w-0 flex-1">
            <p class="truncate text-[15px] font-semibold">
                {result.passed ? 'Solved' : 'Not solved'} · {result.title}
            </p>
            <p class="truncate text-[13px] text-muted-foreground">{detail}</p>
        </div>
        {#if result.rated}
            <span
                class={cn(
                    'inline-flex h-7 flex-none items-center rounded-full px-3 text-[13px] font-semibold tabular-nums',
                    change >= 0 ? 'bg-accent text-accent-foreground' : 'bg-muted text-muted-foreground',
                )}
                data-testid="rating-change"
            >
                {change >= 0 ? '+' : '−'}{Math.abs(change)}
            </span>
        {/if}
        <button
            type="button"
            class="inline-flex size-8 flex-none items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
            aria-label="Close"
            onclick={onclose}
        >
            <X class="size-4" />
        </button>
    </div>
    <div class="h-0.5 bg-transparent">
        <div
            class="h-full origin-left bg-primary motion-safe:animate-[toast-timer_6s_linear_forwards]"
            style="animation-duration: {seconds}s"
        ></div>
    </div>
</div>

<style>
    @keyframes -global-toast-timer {
        from {
            transform: scaleX(1);
        }
        to {
            transform: scaleX(0);
        }
    }
</style>
