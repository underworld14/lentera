<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { Check, MessageCircle, X } from '@lucide/svelte';
    import { untrack } from 'svelte';

    import PracticeHeader from '@/components/practice/PracticeHeader.svelte';
    import PracticeWorkspace from '@/components/practice/PracticeWorkspace.svelte';
    import { Button } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import type { RunState } from '@/lib/runs';
    import { cn } from '@/lib/utils';
    import type { PracticeProblem } from '@/types/practice';

    type Status = 'open' | 'passed' | 'failed' | 'skipped';
    interface Result {
        problemId: number;
        runId: number;
        status: Status;
    }

    let { language, problems }: { language: string; problems: PracticeProblem[] } = $props();

    let results = $state<Result[]>(
        untrack(() => problems.map((p) => ({ problemId: p.id, runId: 0, status: 'open' as Status }))),
    );
    let index = $state(0);
    let sending = $state(false);
    let timer: ReturnType<typeof setTimeout> | undefined;

    const problem = $derived(problems[index] ?? null);
    const resultOf = (id: number) => results.find((r) => r.problemId === id);
    const current = $derived(problem ? resultOf(problem.id) : undefined);

    // Stop the move to the next problem when the page goes away.
    $effect(() => () => clearTimeout(timer));

    // onfinal gets the id of the problem that the run belongs to, so a late
    // result never lands on the problem that is open now.
    function onfinal(id: number, state: RunState) {
        const result = resultOf(id);
        if (!result || result.status === 'passed') return;
        result.runId = state.id;
        result.status = state.status === 'passed' ? 'passed' : 'failed';
        if (result.status === 'passed' && problem?.id === id) {
            clearTimeout(timer);
            timer = setTimeout(next, 900);
        }
    }

    function skip() {
        if (current?.status === 'open') current.status = 'skipped';
        next();
    }

    function next() {
        clearTimeout(timer);
        if (index + 1 < problems.length) {
            index += 1;
            return;
        }
        finish();
    }

    function finish() {
        if (sending) return;
        sending = true;
        router.post(
            '/onboarding/placement',
            {
                results: results
                    .filter((r) => r.status !== 'open')
                    .map((r) => ({ problemId: r.problemId, runId: r.runId, skipped: r.status === 'skipped' })),
            },
            { onFinish: () => (sending = false) },
        );
    }
</script>

<AppLayout bleed>
    {#snippet header()}
        <PracticeHeader
            back="/onboarding"
            backLabel="Back to the first step"
            eyebrow={problems.length ? `Placement · ${index + 1} of ${problems.length}` : 'Placement'}
            title={problem?.title ?? 'Placement'}
            position={problems.length ? `${index + 1} / ${problems.length}` : null}
        />
    {/snippet}

    {#if problem}
        {#each [problem] as shown (shown.id)}
            <PracticeWorkspace problem={shown} {language} checkMode="run" onfinal={(state) => onfinal(shown.id, state)}>
                {#snippet aside()}
                    <div class="border-b p-5" data-testid="placement-list">
                        <h2 class="mb-4 text-base font-semibold">Placement</h2>
                        <ol class="grid gap-3">
                            {#each problems as item, i (item.id)}
                                {@const status = resultOf(item.id)?.status ?? 'open'}
                                <li
                                    class={cn(
                                        'flex items-center gap-3 text-sm',
                                        i === index ? 'font-medium' : 'text-muted-foreground',
                                    )}
                                    data-status={status}
                                >
                                    <span
                                        class={cn(
                                            'flex size-[22px] flex-none items-center justify-center rounded-full border-2',
                                            status === 'passed' && 'border-transparent bg-success-bg text-success',
                                            status === 'failed' && 'border-transparent bg-muted text-destructive',
                                            i === index && status === 'open' && 'border-transparent bg-primary',
                                        )}
                                        aria-hidden="true"
                                    >
                                        {#if status === 'passed'}<Check class="size-3.5" />{/if}
                                        {#if status === 'failed'}<X class="size-3.5" />{/if}
                                    </span>
                                    {item.title}
                                </li>
                            {/each}
                        </ol>
                        <p class="mt-5 flex gap-2.5 rounded-xl bg-muted px-4 py-3 text-[13px]">
                            <MessageCircle class="mt-0.5 size-4 flex-none text-muted-foreground" />
                            Hints are off here. Your results set your starting role.
                        </p>
                    </div>
                {/snippet}
                {#snippet footer()}
                    <div class="border-t p-4 text-center">
                        {#if current?.status === 'passed'}
                            <Button type="button" class="h-11 w-full" onclick={next} disabled={sending}>
                                {index + 1 < problems.length ? 'Next problem' : 'See my role'}
                            </Button>
                        {:else}
                            <Button
                                type="button"
                                variant="ghost"
                                class="text-muted-foreground"
                                onclick={skip}
                                disabled={sending}
                                data-testid="placement-skip"
                            >
                                {current?.status === 'failed' ? 'Move on' : 'Skip this problem'}
                            </Button>
                        {/if}
                    </div>
                {/snippet}
            </PracticeWorkspace>
        {/each}
    {:else}
        <div class="mx-auto mt-16 max-w-md px-6 text-center">
            <h1 class="text-xl font-semibold">No placement problems are ready</h1>
            <p class="mt-2 text-sm text-muted-foreground">You start as a Beginner. You can practice later.</p>
            <Button type="button" class="mt-6 h-11" onclick={finish} disabled={sending}>Continue</Button>
        </div>
    {/if}
</AppLayout>
