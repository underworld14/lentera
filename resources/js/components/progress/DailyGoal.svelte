<script lang="ts">
    import { Flame } from '@lucide/svelte';

    import { cn } from '@/lib/utils';
    import type { DailyProgress } from '@/types/progress';

    let {
        progress,
        short = false,
        showStreak = true,
    }: { progress: DailyProgress; short?: boolean; showStreak?: boolean } = $props();

    const radius = 8;
    const circumference = 2 * Math.PI * radius;
    const ratio = $derived(progress.goalXp > 0 ? Math.min(progress.todayXp / progress.goalXp, 1) : 0);
    const reached = $derived(progress.goalXp > 0 && progress.todayXp >= progress.goalXp);
    const streakLabel = $derived(`${progress.streak}-day streak`);
    const goalLabel = $derived(`Daily goal: ${progress.todayXp} / ${progress.goalXp} XP`);
    const badge =
        'inline-flex h-8 flex-none items-center gap-1 rounded-full px-2.5 text-[13px] font-medium tabular-nums';
</script>

<div class="flex items-center gap-2" data-testid="daily-goal">
    {#if showStreak}
        <span
            class={cn(
                badge,
                'hidden sm:inline-flex',
                progress.streak > 0 ? 'bg-accent text-accent-foreground' : 'bg-muted text-muted-foreground',
            )}
            role="img"
            aria-label={streakLabel}
            title={streakLabel}
            data-testid="daily-goal-streak"
        >
            <Flame class={cn('size-4', progress.streak > 0 && 'fill-primary')} aria-hidden="true" />
            {short ? progress.streak : `${progress.streak} ${progress.streak === 1 ? 'day' : 'days'}`}
        </span>
    {/if}
    <span class={cn(badge, 'bg-muted text-muted-foreground')} title={goalLabel}>
        <svg width="18" height="18" viewBox="0 0 20 20" class="-rotate-90" aria-hidden="true">
            <circle cx="10" cy="10" r={radius} fill="none" class="stroke-border" stroke-width="3" />
            <circle
                cx="10"
                cy="10"
                r={radius}
                fill="none"
                class={cn(
                    'transition-[stroke-dashoffset] duration-400 ease-out motion-reduce:transition-none',
                    reached ? 'stroke-success' : 'stroke-ring',
                )}
                stroke-width="3"
                stroke-linecap="round"
                stroke-dasharray={circumference}
                stroke-dashoffset={circumference * (1 - ratio)}
            />
        </svg>
        <span class="sr-only">Daily goal</span>
        <span data-testid="daily-goal-xp">
            {progress.todayXp} / {progress.goalXp}<span class="hidden sm:inline">{' XP'}</span>
        </span>
    </span>
</div>
