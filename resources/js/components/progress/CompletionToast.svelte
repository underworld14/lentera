<script lang="ts">
    import { Check, X } from '@lucide/svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { playCompletionSound } from '@/lib/sound';
    import { cn } from '@/lib/utils';
    import type { Completion, DailyProgress } from '@/types/progress';

    // A new completion object shows the toast again. goalOnly hides the
    // completion card, for a page that shows the completion itself, such as
    // the result panel of the challenge page. The daily goal card then shows
    // at the bottom centre, away from the code.
    let {
        completion,
        progress = null,
        goalOnly = false,
        duration = 6000,
    }: {
        completion: Completion | null;
        progress?: DailyProgress | null;
        goalOnly?: boolean;
        duration?: number;
    } = $props();

    let shown = $derived(completion);
    const goalMet = $derived(
        !!completion &&
            !!progress &&
            completion.xp > 0 &&
            progress.goalXp > 0 &&
            progress.todayXp >= progress.goalXp &&
            progress.todayXp - completion.xp < progress.goalXp,
    );
    let goalShown = $derived(goalMet);

    $effect(() => {
        if (completion) playCompletionSound(!!completion.chapter);
    });

    let paused = $state(false);
    let region = $state<HTMLElement | null>(null);
    let returnFocus: HTMLElement | null = null;

    const radius = 8;
    const circumference = 2 * Math.PI * radius;
    const ratio = $derived(progress && progress.goalXp > 0 ? Math.min(progress.todayXp / progress.goalXp, 1) : 0);
    const title = $derived(shown?.chapter ? 'Chapter complete' : 'Lesson complete');
    const detail = $derived(
        shown?.chapter
            ? `${shown.chapter.title} · ${shown.chapter.lessons} of ${shown.chapter.lessons} lessons`
            : (shown?.lesson ?? ''),
    );

    // The timer stops while the pointer or the focus is on the toast, so
    // the user has time to read it or to use the link.
    let remaining = 0;
    let timed: Completion | null = null;
    $effect(() => {
        if (!shown || paused) return;
        if (shown !== timed) {
            timed = shown;
            remaining = duration;
        }
        const started = Date.now();
        const timer = setTimeout(close, remaining);
        return () => {
            clearTimeout(timer);
            remaining = Math.max(remaining - (Date.now() - started), 0);
        };
    });

    function close() {
        const hadFocus = !!region?.contains(document.activeElement);
        shown = null;
        goalShown = false;
        paused = false;
        if (hadFocus) {
            const target = returnFocus?.isConnected ? returnFocus : document.querySelector<HTMLElement>('main');
            target?.focus();
        }
        returnFocus = null;
    }

    function onfocusin(event: FocusEvent) {
        paused = true;
        const from = event.relatedTarget;
        if (from instanceof HTMLElement && !region?.contains(from)) returnFocus = from;
    }

    function onfocusout(event: FocusEvent) {
        if (!region?.contains(event.relatedTarget as Node | null)) paused = false;
    }

    function onkeydown(event: KeyboardEvent) {
        if (event.key !== 'Escape' || !((shown && !goalOnly) || goalShown)) return;
        // An open dialog takes Escape first.
        if (document.querySelector('[role="dialog"], [role="alertdialog"]')) return;
        close();
    }

    const card =
        'toast-in relative flex w-full items-center gap-3.5 overflow-hidden rounded-xl bg-card py-3 pr-3 pl-4 text-card-foreground shadow-[var(--shadow-toast)] motion-reduce:animate-none max-sm:gap-3 max-sm:pl-3';
    const closeButton =
        'inline-flex size-8 flex-none items-center justify-center rounded-lg text-muted-foreground transition-[background-color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-[.97] motion-reduce:transition-none motion-reduce:active:scale-100';
</script>

<svelte:window {onkeydown} />

<!-- The live region stays in the page, so screen readers read each new toast. -->
<div
    bind:this={region}
    role="status"
    aria-live="polite"
    aria-atomic="true"
    class={cn(
        'pointer-events-none fixed left-1/2 z-50 flex w-[min(500px,calc(100vw-24px))] -translate-x-1/2 flex-col gap-3',
        goalOnly ? 'bottom-[88px]' : 'top-[72px]',
    )}
    data-testid="completion-toast"
    onpointerenter={() => (paused = true)}
    onpointerleave={() => (paused = region?.contains(document.activeElement) ?? false)}
    {onfocusin}
    {onfocusout}
>
    {#if shown && !goalOnly}
        {#key shown}
            <div class={cn(card, 'pointer-events-auto pb-3.5')} data-testid="completion-card">
                <span class="max-sm:hidden"><LanternMascot width={44} mood="happy" /></span>
                <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="text-[15px] font-semibold">{title}</span>
                    <span class="truncate text-[13px] text-muted-foreground">{detail}</span>
                </div>
                {#if shown.xp > 0}
                    <span
                        class="inline-flex h-7 flex-none items-center rounded-full bg-accent px-3 text-sm font-semibold whitespace-nowrap text-accent-foreground"
                    >
                        +{shown.xp} XP
                    </span>
                {/if}
                {#if progress && progress.goalXp > 0}
                    <span
                        role="img"
                        aria-label={`Daily goal ${progress.todayXp} / ${progress.goalXp}`}
                        class="inline-flex flex-none items-center gap-1.5 text-[13px] font-semibold tabular-nums max-sm:hidden"
                    >
                        <svg width="20" height="20" viewBox="0 0 20 20" class="-rotate-90" aria-hidden="true">
                            <circle cx="10" cy="10" r={radius} fill="none" class="stroke-border" stroke-width="3" />
                            <circle
                                cx="10"
                                cy="10"
                                r={radius}
                                fill="none"
                                class="stroke-ring"
                                stroke-width="3"
                                stroke-linecap="round"
                                stroke-dasharray={`${circumference * ratio} ${circumference}`}
                            />
                        </svg>
                        {progress.todayXp} / {progress.goalXp}
                    </span>
                {/if}
                <button type="button" class={closeButton} aria-label="Close" onclick={close}>
                    <X class="size-4" />
                </button>
                <span
                    aria-hidden="true"
                    class="toast-timer absolute bottom-0 left-0 h-[3px] w-full origin-left bg-ring motion-reduce:hidden"
                    style:animation-duration={`${duration}ms`}
                    style:animation-play-state={paused ? 'paused' : 'running'}
                    data-testid="completion-timer"
                ></span>
            </div>
        {/key}
    {/if}
    {#if goalShown && progress}
        <div class={cn(card, 'pointer-events-auto', goalOnly && 'toast-up')} data-testid="goal-card">
            <span
                aria-hidden="true"
                class="flex size-10 flex-none items-center justify-center rounded-full bg-success-bg text-success"
            >
                <Check class="size-5" />
            </span>
            <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                <span class="text-[15px] font-semibold">Daily goal met</span>
                <span class="truncate text-[13px] text-muted-foreground">
                    {progress.todayXp} / {progress.goalXp} XP · see you tomorrow
                </span>
            </div>
            <button type="button" class={closeButton} aria-label="Close" onclick={() => (goalShown = false)}>
                <X class="size-4" />
            </button>
        </div>
    {/if}
</div>

<style>
    .toast-in {
        animation: toast-in 0.24s cubic-bezier(0.23, 1, 0.32, 1) both;
    }
    .toast-up {
        animation-name: toast-up;
    }
    @keyframes toast-up {
        from {
            opacity: 0;
            transform: translateY(16px);
        }
        to {
            opacity: 1;
            transform: translateY(0);
        }
    }
    @keyframes toast-in {
        from {
            opacity: 0;
            transform: translateY(-16px);
        }
        to {
            opacity: 1;
            transform: translateY(0);
        }
    }
    .toast-timer {
        animation-name: toast-timer;
        animation-timing-function: linear;
        animation-fill-mode: forwards;
    }
    @keyframes toast-timer {
        from {
            transform: scaleX(1);
        }
        to {
            transform: scaleX(0);
        }
    }
    @media (prefers-reduced-motion: reduce) {
        .toast-in {
            animation: none;
        }
    }
</style>
