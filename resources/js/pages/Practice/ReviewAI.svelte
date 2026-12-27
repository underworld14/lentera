<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { Bug, Check, X } from '@lucide/svelte';
    import { toast } from 'svelte-sonner';

    import PracticeHeader from '@/components/practice/PracticeHeader.svelte';
    import PracticeWorkspace from '@/components/practice/PracticeWorkspace.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import { Input } from '@/components/ui/input';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { bugLine } from '@/lib/editor/bug-line';
    import { sendJSON } from '@/lib/practice';
    import type { RunState } from '@/lib/runs';
    import { cn } from '@/lib/utils';
    import { renderTutorMarkdown } from '@/lib/tutor-markdown';
    import type { PracticeProblem, PracticeReviewAI } from '@/types/practice';

    // The student finds the line of the bug in code that an AI wrote, then
    // fixes it. The runs are not rated attempts, so the page uses run mode.
    let {
        problem,
        review,
        backUrl,
    }: {
        problem: PracticeProblem;
        review: PracticeReviewAI;
        backUrl: string;
    } = $props();

    // The problem statement is folded, so the task and the lines come first.
    const problemStatement = $derived(renderTutorMarkdown(problem.statement));
    const lines = $derived(review.code.replace(/\r\n/g, '\n').replace(/\n$/, '').split('\n'));

    // The workspace shows the AI code as the starter code, with the task in
    // place of the statement.
    const draftProblem = $derived.by((): PracticeProblem => {
        const lang = problem.languages[review.language];
        const statement = [
            `An AI wrote a solution to **${problem.title}**. One test fails: \`${review.targetTest}\`.`,
            review.lineCheck
                ? '1. Click the line number of the bug.\n2. Fix it, then check.'
                : 'Fix the bug, then check.',
        ].join('\n\n');
        return {
            ...problem,
            title: 'Find the bug',
            statement,
            languages: {
                [review.language]: {
                    ...lang,
                    starter: lang.starter.map((f) => (f.name === review.file ? { ...f, content: review.code } : f)),
                },
            },
        };
    });

    let picked = $state(0);
    let checked = $state<{ line: number; correct: boolean } | null>(null);
    let tries = $state(0);
    let checking = $state(false);
    let typed = $state('');
    let fixed = $state(false);

    const found = $derived(checked?.correct ?? false);

    async function checkLine(line: number) {
        if (!review.lineCheck || !line || checking || found) return;
        picked = line;
        checking = true;
        try {
            const result = await sendJSON<{ correct: boolean }>(
                `/practice/problems/${problem.id}/review-ai/lines`,
                'POST',
                { line },
            );
            tries += 1;
            checked = { line, correct: result.correct };
        } catch (error) {
            toast.error(error instanceof Error ? error.message : 'The line was not checked.');
        } finally {
            checking = false;
        }
    }

    function checkTyped(event: SubmitEvent) {
        event.preventDefault();
        checkLine(Number.parseInt(typed, 10));
    }

    // The gutter click must not start a request in the middle of an editor
    // event, so it waits for the next task.
    const extensions = [bugLine((line) => setTimeout(() => checkLine(line)))];

    function onfinal(state: RunState) {
        fixed = state.outcome === 'passed';
    }
</script>

<AppLayout bleed>
    {#snippet header()}
        <PracticeHeader
            back={backUrl}
            backLabel="Back to the problem"
            eyebrow="Practice · Review AI code"
            title={`${problem.title}, AI draft`}
        />
    {/snippet}

    <PracticeWorkspace
        problem={draftProblem}
        language={review.language}
        checkMode="run"
        checkLabel="Check fix"
        draft="review-ai"
        editorExtensions={review.lineCheck ? extensions : []}
        {onfinal}
    >
        {#snippet statementExtra()}
            <div class="mt-5 grid gap-3">
                <div class="flex flex-wrap gap-1.5">
                    <span class="rounded-full bg-accent px-2.5 py-0.5 text-xs text-accent-foreground">
                        Review AI code
                    </span>
                </div>
                {#if review.lineCheck}
                    <p
                        class="flex gap-2.5 rounded-[10px] bg-muted px-3.5 py-3 text-sm leading-normal"
                        data-testid="review-status"
                    >
                        <Bug class="mt-0.5 size-4 flex-none text-muted-foreground" />
                        {#if found}
                            <span class="text-success">
                                Line {checked?.line} has the bug{tries === 1 ? ', on the first try' : ''}. Now fix it.
                            </span>
                        {:else if checked}
                            <span>Line {checked.line} is not the bug. Look again.</span>
                        {:else}
                            <span>Find the line of the bug on the first try.</span>
                        {/if}
                    </p>
                    {#if !found}
                        <form class="flex items-end gap-2 max-sm:hidden" onsubmit={checkTyped}>
                            <label class="grid flex-1 gap-1 text-xs text-muted-foreground">
                                Or type the line number
                                <Input
                                    type="number"
                                    min="1"
                                    max={lines.length}
                                    bind:value={typed}
                                    class="h-9"
                                    data-testid="review-line-input"
                                />
                            </label>
                            <Button type="submit" variant="outline" size="sm" class="h-9" disabled={checking || !typed}>
                                Check line
                            </Button>
                        </form>

                        <!-- On a phone the lines are rows that are easy to tap. -->
                        <div class="grid gap-3 sm:hidden" data-testid="review-lines">
                            <p class="text-[15px] leading-normal">Tap the line with the bug.</p>
                            <ol
                                role="listbox"
                                aria-label="Code lines"
                                class="overflow-hidden rounded-[10px] bg-code-bg py-1 font-mono text-[13px] shadow-sm"
                            >
                                {#each lines as text, i (i)}
                                    <li
                                        role="option"
                                        aria-selected={picked === i + 1}
                                        tabindex="0"
                                        class={cn(
                                            'flex min-h-11 cursor-pointer items-center gap-2.5 overflow-x-auto px-3',
                                            picked === i + 1 && 'rounded-lg bg-destructive-bg',
                                        )}
                                        onclick={() => (picked = i + 1)}
                                        onkeydown={(event) => {
                                            if (event.key === 'Enter' || event.key === ' ') {
                                                event.preventDefault();
                                                picked = i + 1;
                                            }
                                        }}
                                    >
                                        <span class="w-[18px] flex-none text-right text-(--syn-c)">{i + 1}</span>
                                        <span class="whitespace-pre">{text}</span>
                                    </li>
                                {/each}
                            </ol>
                            <Button
                                type="button"
                                class="h-[52px] text-base"
                                disabled={!picked || checking}
                                onclick={() => checkLine(picked)}
                            >
                                {picked ? `Check line ${picked}` : 'Tap a line'}
                            </Button>
                        </div>
                    {/if}
                {/if}
                <details class="rounded-[10px] border px-3.5 py-2.5" data-testid="review-problem">
                    <summary class="cursor-pointer text-sm font-medium">The problem</summary>
                    <!-- marked makes the HTML and DOMPurify cleans it (renderTutorMarkdown). -->
                    <article class="lesson-prose lesson-prose-compact mt-2">{@html problemStatement}</article>
                </details>
            </div>
        {/snippet}
        {#snippet toolbar()}
            {#if review.lineCheck}
                <span class="mr-auto text-[13px] text-muted-foreground max-sm:hidden" data-testid="review-flag">
                    {#if checked}
                        <span class="inline-flex items-center gap-1">
                            {#if checked.correct}<Check class="size-3.5 text-success" />{:else}<X
                                    class="size-3.5 text-destructive"
                                />{/if}
                            Line {checked.line} flagged
                        </span>
                    {:else}
                        Click a line number to flag the bug
                    {/if}
                </span>
            {/if}
        {/snippet}
        {#snippet resultTop()}
            {#if fixed}
                <div class="mb-4 grid gap-3 rounded-xl bg-success-bg p-4 text-success" data-testid="review-fixed">
                    <p class="font-semibold">You fixed the AI code. All tests pass.</p>
                    <Link href={backUrl} class={cn(buttonVariants({ size: 'sm' }), 'justify-self-start')}>
                        Back to the problem
                    </Link>
                </div>
            {:else}
                <p class="mb-4 text-[13px] text-muted-foreground">
                    The failing test: <span class="font-mono text-foreground">{review.targetTest}</span>
                </p>
            {/if}
        {/snippet}
    </PracticeWorkspace>
</AppLayout>
