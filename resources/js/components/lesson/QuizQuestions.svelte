<script lang="ts">
    import { ArrowRight, Check, LoaderCircle, MessageCircle, X } from '@lucide/svelte';
    import { tick } from 'svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { Button } from '@/components/ui/button';
    import * as Card from '@/components/ui/card';
    import { checkQuizAnswer } from '@/lib/quiz';
    import { playCorrectSound } from '@/lib/sound';
    import { cn } from '@/lib/utils';
    import type { QuizQuestion } from '@/types/course';

    type Answer = { option: number; status: 'checking' | 'correct' | 'wrong' | 'error' };

    // The questions of a quiz lesson, or the practice questions of a mixed
    // lesson. correct holds the chosen options when all answers are correct.
    // onexplain, when it is set, shows Explain after a wrong answer and asks
    // the tutor the question that it gets.
    let {
        lessonUrl,
        questions,
        correct = $bindable(null),
        compact = false,
        onexplain,
    }: {
        lessonUrl: string;
        questions: QuizQuestion[];
        correct?: number[] | null;
        compact?: boolean;
        onexplain?: (question: string) => void;
    } = $props();

    let answers = $state<(Answer | null)[]>([]);
    // One question shows at a time, so the questions do not scroll next to the lesson text.
    let active = $state(0);
    let heading = $state<HTMLElement | null>(null);
    let result = $state<HTMLElement | null>(null);
    let nextButton = $state<HTMLElement | null>(null);

    // The first question after this one that is not correct, then the first one before it, or -1.
    const nextOpen = $derived.by(() => {
        const open = questions.map((_, i) => i).filter((i) => i !== active && answers[i]?.status !== 'correct');
        return open.find((i) => i > active) ?? open[0] ?? -1;
    });

    async function show(question: number) {
        active = question;
        await tick();
        heading?.focus({ preventScroll: true });
        heading?.closest('section')?.scrollIntoView({ block: 'nearest' });
    }

    function stepLabel(question: number): string {
        const status = answers[question]?.status;
        const text = status === 'correct' ? ', correct' : status === 'wrong' ? ', not correct' : '';
        return `Question ${question + 1}${text}`;
    }

    // Keys 1 to 9 choose an option of the question on the screen. In a mixed
    // lesson, the question must have the focus. Keys in a text field or in the
    // code editor do not count.
    function onkeydown(event: KeyboardEvent) {
        if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey) return;
        const n = Number(event.key);
        if (!Number.isInteger(n) || n < 1) return;
        const target = event.target instanceof HTMLElement ? event.target : null;
        if (target?.isContentEditable || target?.closest('input, textarea, select, [role="dialog"], [role="menu"]')) {
            return;
        }
        if (compact && !target?.closest('[data-question]')) return;
        if (n > questions[active].options.length) return;
        event.preventDefault();
        heading?.scrollIntoView({ block: 'nearest' });
        choose(active, n - 1);
    }

    async function choose(question: number, option: number) {
        const current = answers[question];
        if (current?.status === 'correct' || current?.status === 'checking') return;
        answers[question] = { option, status: 'checking' };
        try {
            const right = await checkQuizAnswer(lessonUrl, question, option);
            answers[question] = { option, status: right ? 'correct' : 'wrong' };
            if (right) playCorrectSound();
        } catch {
            answers[question] = { option, status: 'error' };
        }
        const passed = questions.every((_, i) => answers[i]?.status === 'correct');
        correct = passed ? answers.map((a) => a?.option ?? -1) : null;
        // The chosen option is disabled now, so the focus goes to the next step.
        await tick();
        if (question !== active) return;
        nextButton?.focus({ preventScroll: true });
        result?.scrollIntoView({ block: 'nearest' });
    }

    function feedback(answer: Answer | null): string {
        switch (answer?.status) {
            case 'correct':
                return 'Correct.';
            case 'wrong':
                return 'Not quite. Read the lesson again.';
            case 'error':
                return 'The answer was not checked. Try again.';
            default:
                return '';
        }
    }

    function optionClass(question: number, option: number): string {
        const answer = answers[question];
        if (answer?.option !== option) {
            return answer?.status === 'correct'
                ? 'border-border text-muted-foreground'
                : 'border-border hover:bg-muted';
        }
        switch (answer.status) {
            case 'correct':
                return 'border-[1.5px] border-success bg-success-bg';
            case 'wrong':
                return 'border-[1.5px] border-destructive bg-destructive-bg';
            default:
                return 'border-ring';
        }
    }
</script>

<svelte:window {onkeydown} />

{#if questions[active]}
    {@const qi = active}
    {@const q = questions[qi]}
    {@const answer = answers[qi]}
    {@const message = feedback(answer)}
    <section aria-labelledby="question" data-question={qi} class={cn('scroll-mt-20', compact && 'mt-6')}>
        <Card.Root class={cn('gap-4', compact ? 'p-4' : 'p-6')}>
            {#if questions.length > 1}
                <ol aria-label="Questions" class="flex gap-2">
                    {#each questions as _, i (i)}
                        {@const status = answers[i]?.status}
                        <li>
                            <button
                                type="button"
                                aria-label={stepLabel(i)}
                                aria-current={i === qi ? 'step' : undefined}
                                onclick={() => show(i)}
                                class={cn(
                                    'relative flex size-8 items-center justify-center rounded-full text-[13px] font-medium tabular-nums transition-[background-color,transform] duration-150 after:absolute after:-inset-1.5 active:scale-[.94] motion-reduce:transition-none motion-reduce:active:scale-100',
                                    status === 'correct'
                                        ? 'bg-success-bg text-success'
                                        : status === 'wrong'
                                          ? 'bg-destructive-bg text-destructive'
                                          : i === qi
                                            ? 'bg-muted text-foreground'
                                            : 'bg-muted text-muted-foreground hover:text-foreground',
                                    i === qi && 'shadow-[0_0_0_2px_var(--card),0_0_0_4px_currentColor]',
                                )}
                            >
                                {#if status === 'correct'}
                                    <Check class="size-4" strokeWidth={2.5} />
                                {:else if status === 'wrong'}
                                    <X class="size-4" strokeWidth={2.5} />
                                {:else}
                                    {i + 1}
                                {/if}
                            </button>
                        </li>
                    {/each}
                </ol>
            {/if}
            <h2 bind:this={heading} id="question" tabindex="-1" class="text-lg font-semibold outline-none">
                {q.question}
            </h2>
            <div role="group" aria-labelledby="question" class="flex flex-col gap-2">
                {#each q.options as option, oi (oi)}
                    <button
                        type="button"
                        aria-pressed={answer?.option === oi}
                        aria-keyshortcuts={oi < 9 ? String(oi + 1) : undefined}
                        disabled={answer?.status === 'correct' || answer?.status === 'checking'}
                        onclick={() => choose(qi, oi)}
                        class={cn(
                            'flex min-h-13 items-center gap-3 rounded-[10px] border px-4 py-3 text-left text-[15px] transition-colors duration-150 disabled:cursor-default motion-reduce:transition-none',
                            optionClass(qi, oi),
                        )}
                    >
                        <span
                            class="flex size-6 flex-none items-center justify-center rounded-md bg-muted text-xs font-medium text-muted-foreground tabular-nums"
                        >
                            {#if answer?.option === oi && answer.status === 'correct'}
                                <Check class="size-4 text-success" strokeWidth={2.5} />
                            {:else if answer?.option === oi && answer.status === 'wrong'}
                                <X class="size-4 text-destructive" strokeWidth={2.5} />
                            {:else if answer?.option === oi && answer.status === 'checking'}
                                <LoaderCircle class="size-4 animate-spin motion-reduce:animate-none" />
                            {:else}
                                {oi + 1}
                            {/if}
                        </span>
                        <span class="flex-1">{option}</span>
                    </button>
                {/each}
            </div>
            <!-- The live region is always in the page. A screen reader then reads the new text. -->
            <p role="status" class="sr-only" data-testid={`quiz-status-${qi}`}>{message}</p>
            {#if answer && message}
                <!-- On a phone, the bar with Complete lesson covers the bottom of the screen. -->
                <div
                    bind:this={result}
                    class="flex scroll-mb-4 flex-wrap items-center justify-between gap-3 max-sm:scroll-mb-36"
                >
                    <p
                        aria-hidden="true"
                        class={cn(
                            'flex items-center gap-3 text-[15px]',
                            answer.status === 'correct' ? 'font-semibold text-success' : 'font-medium text-destructive',
                        )}
                    >
                        <LanternMascot width={40} mood={answer.status === 'correct' ? 'happy' : 'sad'} />
                        {message}
                    </p>
                    {#if answer.status !== 'correct'}
                        <div class="flex gap-2">
                            {#if answer.status === 'wrong' && onexplain}
                                <Button
                                    type="button"
                                    variant="ghost"
                                    onclick={() =>
                                        onexplain(
                                            `Why is “${q.options[answer.option]}” not the answer to “${q.question}”?`,
                                        )}
                                >
                                    <MessageCircle class="size-4" />
                                    Explain
                                </Button>
                            {/if}
                            <Button type="button" variant="outline" onclick={() => (answers[qi] = null)}>
                                Try again
                            </Button>
                        </div>
                    {:else if nextOpen !== -1}
                        <Button type="button" bind:ref={nextButton} onclick={() => show(nextOpen)}>
                            Next question
                            <ArrowRight aria-hidden="true" />
                        </Button>
                    {/if}
                </div>
            {/if}
        </Card.Root>
    </section>
{/if}
