<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { Check, ChevronLeft, CircleX, CloudOff, LoaderCircle, ShieldCheck, Sparkles } from '@lucide/svelte';
    import { onMount, untrack } from 'svelte';

    import ConceptChip from '@/components/practice/ConceptChip.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { sendJSON } from '@/lib/practice';
    import { cn } from '@/lib/utils';
    import {
        conceptName,
        formatRating,
        languageNames,
        type PracticeFeatures,
        type PracticeSkill,
    } from '@/types/practice';

    type Status = 'generating' | 'verifying' | 'ready' | 'rejected';
    interface Generation {
        id: number;
        status: Status;
        concept: string;
        language: string;
        problemId: number | null;
        reason: string | null;
        createdAt: string;
    }

    let {
        language,
        languages,
        concepts,
        concept: askedConcept,
        features,
        generator,
    }: {
        language: string;
        languages: string[];
        concepts: PracticeSkill[];
        concept: string;
        features: PracticeFeatures;
        generator: 'ready' | 'not_configured' | 'unreachable';
    } = $props();

    let concept = $state(
        untrack(() => (concepts.some((c) => c.concept === askedConcept) ? askedConcept : (concepts[0]?.concept ?? ''))),
    );
    let chosenLanguage = $state(untrack(() => language));
    let current = $state<Generation | null>(null);
    let recent = $state<Generation[]>([]);
    let error = $state<string | null>(null);
    let sending = $state(false);
    let timer: ReturnType<typeof setTimeout> | null = null;

    const rating = $derived(concepts.find((c) => c.concept === concept)?.rating ?? null);
    const busy = $derived(sending || current?.status === 'generating' || current?.status === 'verifying');

    onMount(() => {
        if (features.generate) loadRecent();
        return () => stop();
    });

    function stop() {
        if (timer) clearTimeout(timer);
        timer = null;
    }

    async function loadRecent() {
        try {
            const body = await sendJSON<Generation[] | { data: Generation[] }>('/practice/generations', 'GET');
            recent = Array.isArray(body) ? body : (body.data ?? []);
        } catch {
            recent = [];
        }
    }

    async function generate() {
        if (!features.generate || !concept || busy) return;
        stop();
        sending = true;
        error = null;
        try {
            const started = await sendJSON<{ id: number; status: Status; url: string }>(
                '/practice/generations',
                'POST',
                { concept, language: chosenLanguage },
            );
            current = {
                id: started.id,
                status: started.status,
                concept,
                language: chosenLanguage,
                problemId: null,
                reason: null,
                createdAt: new Date().toISOString(),
            };
            poll(started.url || `/practice/generations/${started.id}`);
        } catch (e) {
            error = e instanceof Error ? e.message : 'The problem was not generated.';
        } finally {
            sending = false;
        }
    }

    function poll(url: string) {
        timer = setTimeout(async () => {
            try {
                current = await sendJSON<Generation>(url, 'GET');
            } catch (e) {
                error = e instanceof Error ? e.message : 'The state of the problem is not known.';
                return;
            }
            if (current.status === 'generating' || current.status === 'verifying') {
                poll(url);
            } else {
                loadRecent();
            }
        }, 2000);
    }

    const problemUrl = (g: Generation) => `/practice/problems/${g.problemId}?language=${g.language}`;
    const steps: Status[] = ['generating', 'verifying'];
    const label = 'mb-2 block text-sm font-medium';
</script>

<AppLayout>
    <Link
        href="/practice"
        class="mb-4 inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
    >
        <ChevronLeft class="size-4" /> Practice
    </Link>
    <h1 class="mb-8 text-3xl font-semibold tracking-[-0.03em] sm:text-4xl">Generate a problem</h1>

    <div class="grid items-start gap-6 lg:grid-cols-[360px_minmax(0,1fr)]">
        <form
            class="rounded-2xl border bg-card p-6"
            onsubmit={(event) => {
                event.preventDefault();
                generate();
            }}
        >
            <label class={label} for="concept">Concept</label>
            <select
                id="concept"
                bind:value={concept}
                class="h-11 w-full rounded-lg border bg-control px-3 text-sm"
                disabled={!concepts.length}
            >
                {#each concepts as option (option.concept)}
                    <option value={option.concept}>{conceptName(option.concept)}</option>
                {/each}
            </select>

            <span class={cn(label, 'mt-5')} id="language-label">Language</span>
            <div
                class="grid grid-cols-3 gap-1 rounded-xl bg-muted p-1"
                role="radiogroup"
                aria-labelledby="language-label"
            >
                {#each languages as option (option)}
                    <button
                        type="button"
                        role="radio"
                        aria-checked={chosenLanguage === option}
                        class={cn(
                            'h-9 rounded-lg text-[13px] text-muted-foreground transition-colors',
                            chosenLanguage === option && 'bg-card font-medium text-foreground shadow-xs',
                        )}
                        onclick={() => (chosenLanguage = option)}
                    >
                        {languageNames[option] ?? option}
                    </button>
                {/each}
            </div>
            {#if rating !== null}
                <p class="mt-2 text-[13px] text-muted-foreground">Your rating: {formatRating(rating)}</p>
            {/if}

            <Button
                type="submit"
                class="mt-6 h-11 w-full"
                disabled={!features.generate || busy || !concept}
                data-testid="generate"
            >
                {#if sending}<LoaderCircle class="size-4 animate-spin motion-reduce:animate-none" />{/if}
                Generate problem
            </Button>
            {#if !concepts.length}
                <p class="mt-3 text-[13px] text-muted-foreground">Finish a lesson to unlock a concept first.</p>
            {/if}
        </form>

        <div class="grid gap-4">
            {#if !features.generate}
                <section class="rounded-2xl border bg-card p-6" data-testid="generate-offline" data-state={generator}>
                    <CloudOff class="size-6 text-muted-foreground" />
                    <h2 class="mt-3 text-lg font-semibold">The problem generator is offline</h2>
                    <p class="mt-1 text-sm text-muted-foreground">
                        {#if generator === 'unreachable'}
                            The server cannot reach the LLM provider, so it cannot make new problems now. Practice the
                            problems in the stock and today's queue.
                        {:else}
                            This server has no LLM set up, so it cannot make new problems. Practice the problems in
                            today's queue.
                        {/if}
                    </p>
                    <Link href="/practice" class={cn(buttonVariants({ variant: 'secondary' }), 'mt-5 h-10')}>
                        Back to the queue
                    </Link>
                </section>
            {:else if error}
                <section class="rounded-2xl border bg-card p-6" role="alert">
                    <p class="flex items-center gap-2 font-semibold text-destructive">
                        <CircleX class="size-5" /> Not generated
                    </p>
                    <p class="mt-2 text-sm text-muted-foreground">{error}</p>
                </section>
            {:else if current}
                <section class="rounded-2xl border bg-card p-6" data-testid="generation" data-status={current.status}>
                    {#if current.status === 'generating' || current.status === 'verifying'}
                        <p class="text-[13px] text-muted-foreground">
                            {current.status === 'generating' ? '1 · Generating' : '2 · Verifying'}
                        </p>
                        <ul class="mt-3 grid gap-3">
                            {#each steps as step (step)}
                                {@const done = step === 'generating' && current.status === 'verifying'}
                                {@const active = step === current.status}
                                <li class={cn('flex items-center gap-3', !done && !active && 'text-muted-foreground')}>
                                    {#if done}
                                        <Check class="size-5 text-success" />
                                    {:else if active}
                                        <LoaderCircle
                                            class="size-5 animate-spin text-primary motion-reduce:animate-none"
                                        />
                                    {:else}
                                        <span class="size-5 rounded-full border-2"></span>
                                    {/if}
                                    <span class={cn(active && 'font-semibold')}>
                                        {step === 'generating'
                                            ? 'Writing the problem and its tests'
                                            : 'Testing it in the sandbox'}
                                    </span>
                                </li>
                            {/each}
                        </ul>
                    {:else if current.status === 'ready'}
                        <p class="text-[13px] text-muted-foreground">3 · Ready</p>
                        <h2 class="mt-2 text-xl font-semibold">Your problem is ready</h2>
                        <div class="mt-3 flex flex-wrap items-center gap-2">
                            <ConceptChip concept={current.concept} />
                            <span class="inline-flex items-center gap-1 text-[13px] text-success">
                                <ShieldCheck class="size-4" /> Verified
                            </span>
                        </div>
                        {#if current.problemId}
                            <Link
                                href={problemUrl(current)}
                                class={cn(buttonVariants(), 'mt-6 h-11 w-full')}
                                data-testid="start-problem"
                            >
                                Start problem
                            </Link>
                        {/if}
                    {:else}
                        <p class="text-[13px] text-muted-foreground">3 · Rejected</p>
                        <p class="mt-2 flex items-center gap-2 text-lg font-semibold text-destructive">
                            <CircleX class="size-5" /> Rejected
                        </p>
                        <!-- The reason can hold sandbox output, so it shows four lines at most. -->
                        <p
                            class="mt-1 line-clamp-4 text-sm break-words text-muted-foreground"
                            title={current.reason ?? undefined}
                        >
                            {current.reason ?? 'The problem did not pass the checks, so it was not saved.'}
                        </p>
                        <Button type="button" variant="secondary" class="mt-6 h-11 w-full" onclick={generate}>
                            Generate again
                        </Button>
                    {/if}
                </section>
            {:else}
                <section class="rounded-2xl border border-dashed p-6 text-sm text-muted-foreground">
                    <Sparkles class="mb-3 size-5 text-primary" />
                    Pick a concept. A new problem is tested in the sandbox before you see it. This takes about a minute.
                </section>
            {/if}

            {#if features.generate && recent.length}
                <section class="rounded-2xl border bg-card p-6">
                    <h2 class="mb-3 text-sm font-semibold">Recent</h2>
                    <ul class="divide-y">
                        {#each recent as g (g.id)}
                            <li class="flex items-center gap-3 py-2.5 text-sm">
                                <span class="flex-1">
                                    {conceptName(g.concept)} · {languageNames[g.language] ?? g.language}
                                </span>
                                {#if g.status === 'ready' && g.problemId}
                                    <Link href={problemUrl(g)} class="font-medium text-primary hover:underline">
                                        Open
                                    </Link>
                                {:else}
                                    <span class="text-muted-foreground capitalize">{g.status}</span>
                                {/if}
                            </li>
                        {/each}
                    </ul>
                </section>
            {/if}
        </div>
    </div>
</AppLayout>
