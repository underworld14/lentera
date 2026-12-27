<script lang="ts">
    import { Link, router } from '@inertiajs/svelte';
    import { ArrowRight, Bot, Flag } from '@lucide/svelte';
    import { onMount } from 'svelte';
    import { toast } from 'svelte-sonner';

    import PracticeHeader from '@/components/practice/PracticeHeader.svelte';
    import PracticeWorkspace from '@/components/practice/PracticeWorkspace.svelte';
    import ResultToast from '@/components/practice/ResultToast.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import * as Dialog from '@/components/ui/dialog';
    import { Textarea } from '@/components/ui/textarea';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { keepResult, RequestError, sendJSON, takeResult } from '@/lib/practice';
    import type { RunState } from '@/lib/runs';
    import { cn } from '@/lib/utils';
    import {
        conceptName,
        type Difficulty,
        type PracticeExplanation,
        type PracticeFeatures,
        type PracticeProblem,
        type PracticeResult,
    } from '@/types/practice';

    let {
        problem,
        language,
        ratings,
        difficulty,
        generated,
        queue,
        nextUrl,
        features,
    }: {
        problem: PracticeProblem;
        language: string;
        ratings: Record<string, number>;
        difficulty: Difficulty;
        generated: boolean;
        queue: { position: number; size: number } | null;
        nextUrl: string;
        features: PracticeFeatures;
    } = $props();

    const concept = $derived(problem.concepts[0] ?? 'practice');
    const position = $derived(queue ? `${queue.position} / ${queue.size}` : null);

    let shown = $state<PracticeResult | null>(null);
    let finished = $state<RunState | null>(null);
    let explained = $state<PracticeExplanation | null>(null);
    let tutorOffline = $state(false);
    let answer = $state('');
    let sending = $state(false);
    let flagOpen = $state(false);
    let flagReason = $state('');
    let flagged = $state(false);

    onMount(() => {
        shown = takeResult();
    });

    function resultOf(state: RunState): PracticeResult | null {
        const attempt = state.practice;
        if (!attempt) return null;
        const before = ratings[concept] ?? 1000;
        return {
            title: problem.title,
            passed: attempt.passed,
            rated: attempt.rated,
            concept,
            before,
            after: before + attempt.ratingChange,
            nextReview: attempt.nextReview,
        };
    }

    // A passed submit goes to the next problem, which shows the result. A
    // failed submit stays here, so the failed tests stay in view.
    function onfinal(state: RunState) {
        const result = resultOf(state);
        if (!result) return;
        finished = state;
        if (result.passed && !features.explain) {
            keepResult(result);
            router.visit(nextUrl);
            return;
        }
        shown = result;
    }

    function next() {
        router.visit(nextUrl);
    }

    const minAnswer = 20;
    const answerShort = $derived(answer.trim().length < minAnswer);

    async function explain() {
        if (!finished || answerShort || sending) return;
        sending = true;
        try {
            explained = await sendJSON<PracticeExplanation>(`/practice/problems/${problem.id}/explanations`, 'POST', {
                text: answer.trim(),
                runId: finished.id,
            });
        } catch (error) {
            if (error instanceof RequestError && error.status === 503) {
                tutorOffline = true;
                return;
            }
            toast.error(error instanceof Error ? error.message : 'The answer was not sent.');
        } finally {
            sending = false;
        }
    }

    async function flag(event: SubmitEvent) {
        event.preventDefault();
        if (!flagReason.trim() || sending) return;
        sending = true;
        try {
            await sendJSON(`/practice/problems/${problem.id}/flags`, 'POST', { reason: flagReason.trim() });
            flagged = true;
            flagOpen = false;
            toast.success('Thank you. The problem is flagged.');
        } catch (error) {
            toast.error(error instanceof Error ? error.message : 'The flag was not sent.');
        } finally {
            sending = false;
        }
    }
</script>

<AppLayout bleed>
    {#snippet header()}
        <PracticeHeader
            back="/practice"
            backLabel="Back to practice"
            eyebrow={`Practice · ${conceptName(concept)}`}
            title={problem.title}
            {position}
        >
            {#snippet actions()}
                {#if features.reviewAI}
                    <Link
                        href={`/practice/problems/${problem.id}/review-ai`}
                        class={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'max-sm:hidden')}
                    >
                        <Bot class="size-4" /> Review AI code
                    </Link>
                {/if}
            {/snippet}
        </PracticeHeader>
    {/snippet}

    <div class="relative">
        {#if shown}
            <ResultToast result={shown} onclose={() => (shown = null)} />
        {/if}
        <PracticeWorkspace {problem} {language} checkMode="submit" {difficulty} {generated} {onfinal}>
            {#snippet statementExtra()}
                {#if features.reviewAI}
                    <Link
                        href={`/practice/problems/${problem.id}/review-ai`}
                        class="mt-6 flex items-center gap-1.5 text-[13px] font-medium text-primary sm:hidden"
                    >
                        <Bot class="size-3.5" /> Review AI code for this problem
                    </Link>
                {/if}
                {#if features.flag}
                    <button
                        type="button"
                        class="mt-6 inline-flex items-center gap-1.5 text-[13px] text-muted-foreground hover:text-foreground disabled:opacity-60"
                        disabled={flagged}
                        onclick={() => (flagOpen = true)}
                    >
                        <Flag class="size-3.5" />
                        {flagged ? 'Flagged' : 'Flag this problem'}
                    </button>
                {/if}
            {/snippet}
            {#snippet resultTop(run)}
                {#if features.explain && finished?.practice?.passed && run?.id === finished.id}
                    <div class="mb-4 rounded-xl bg-muted p-4" data-testid="explain">
                        <p class="text-xs text-muted-foreground">Explain it</p>
                        <p class="mb-3 text-sm font-medium">Tell why your solution works, in one or two sentences.</p>
                        {#if explained}
                            <div data-testid="explain-grade">
                                <p class="text-sm font-medium">
                                    Grade {explained.grade} / {explained.maxGrade}
                                </p>
                                {#if explained.feedback}
                                    <p class="mt-1 text-sm text-muted-foreground">{explained.feedback}</p>
                                {/if}
                            </div>
                        {:else if tutorOffline}
                            <p class="text-sm text-muted-foreground" data-testid="explain-offline">
                                The tutor is offline, so it cannot grade your answer now. You can continue.
                            </p>
                        {:else}
                            <Textarea bind:value={answer} rows={3} maxlength={4000} aria-label="Your answer" />
                            <div class="mt-3 flex items-center gap-3">
                                <Button
                                    type="button"
                                    variant="outline"
                                    disabled={sending || answerShort}
                                    onclick={explain}
                                >
                                    {sending ? 'Grading…' : 'Send answer'}
                                </Button>
                                {#if answer.trim() && answerShort}
                                    <span class="text-xs text-muted-foreground">
                                        Write at least {minAnswer} characters.
                                    </span>
                                {/if}
                            </div>
                        {/if}
                    </div>
                {/if}
            {/snippet}
            {#snippet footer()}
                {#if finished}
                    <div class="border-t p-4">
                        <Button type="button" class="h-11 w-full" onclick={next} data-testid="next-problem">
                            {queue ? 'Next problem' : 'Continue'}
                            <ArrowRight class="size-4" />
                        </Button>
                    </div>
                {/if}
            {/snippet}
        </PracticeWorkspace>
    </div>
</AppLayout>

{#if features.flag}
    <Dialog.Root bind:open={flagOpen}>
        <Dialog.Content class="sm:max-w-md">
            <Dialog.Header>
                <Dialog.Title>Flag this problem</Dialog.Title>
                <Dialog.Description>
                    Tell what is wrong, for example a wrong test or an unclear statement.
                </Dialog.Description>
            </Dialog.Header>
            <form onsubmit={flag} class="grid gap-4">
                <Textarea bind:value={flagReason} rows={4} maxlength={500} aria-label="Reason" required />
                <Dialog.Footer>
                    <Button type="submit" disabled={sending || !flagReason.trim()}>Send flag</Button>
                </Dialog.Footer>
            </form>
        </Dialog.Content>
    </Dialog.Root>
{/if}
