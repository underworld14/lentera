<script lang="ts">
    import { Link, page } from '@inertiajs/svelte';
    import { ChevronLeft } from '@lucide/svelte';
    import type { Snippet } from 'svelte';

    import DailyGoal from '@/components/progress/DailyGoal.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import ThemeToggle from '@/components/shell/ThemeToggle.svelte';
    import { cn } from '@/lib/utils';
    import type { SharedProps } from '@/types/shared';

    // The header of a practice problem or a placement problem: a back link,
    // the place of the page and the title.
    let {
        back,
        backLabel,
        eyebrow,
        title,
        position = null,
        actions,
    }: {
        back: string;
        backLabel: string;
        eyebrow: string;
        title: string;
        position?: string | null;
        actions?: Snippet;
    } = $props();

    const progress = $derived((page.props as SharedProps).progress ?? null);
    const iconButton =
        'inline-flex size-10 flex-none items-center justify-center rounded-lg text-muted-foreground transition-[background-color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-[.97] motion-reduce:active:scale-100 max-sm:size-11';
</script>

<header
    class="sticky top-0 z-40 flex h-14 flex-none items-center gap-2 border-b bg-card px-2 sm:gap-3 sm:px-4"
    data-testid="practice-header"
>
    <Link href="/dashboard" class={cn(iconButton, 'text-foreground max-sm:hidden')} aria-label="Home">
        <LenteraLogo size={22} />
    </Link>
    <span aria-hidden="true" class="h-6 w-px flex-none bg-border max-sm:hidden"></span>
    <Link href={back} class={iconButton} aria-label={backLabel}>
        <ChevronLeft class="size-5 sm:size-4" />
    </Link>
    <div class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="truncate text-xs text-muted-foreground">
            {eyebrow}{#if position}<span class="sm:hidden"> · {position}</span>{/if}
        </span>
        <span class="truncate text-sm font-semibold">{title}</span>
    </div>
    {#if position}
        <span class="mr-1 text-[13px] text-muted-foreground tabular-nums max-sm:hidden" data-testid="queue-position">
            {position}
        </span>
    {/if}
    {@render actions?.()}
    <ThemeToggle class="max-sm:hidden" />
    {#if progress}
        <div class="mr-2 sm:mr-0"><DailyGoal {progress} short /></div>
    {/if}
</header>
