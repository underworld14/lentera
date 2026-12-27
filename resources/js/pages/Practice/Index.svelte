<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { ChevronDown, Monitor, ShieldCheck, Smartphone, Sparkles } from '@lucide/svelte';

    import ConceptChip from '@/components/practice/ConceptChip.svelte';
    import QueueRing from '@/components/practice/QueueRing.svelte';
    import RoleBadge from '@/components/practice/RoleBadge.svelte';
    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import * as DropdownMenu from '@/components/ui/dropdown-menu';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { cn } from '@/lib/utils';
    import {
        conceptName,
        formatRating,
        languageNames,
        ratingWidth,
        type LessonLink,
        type PracticeFeatures,
        type PracticeQueue,
        type PracticeSkill,
    } from '@/types/practice';

    let {
        language,
        languages,
        role,
        queue,
        unlocked,
        concepts,
        weakest,
        firstLesson,
        features,
    }: {
        language: string;
        languages: string[];
        role: string;
        queue: PracticeQueue;
        unlocked: number;
        concepts: number;
        weakest: PracticeSkill | null;
        firstLesson: LessonLink | null;
        features: PracticeFeatures;
    } = $props();

    const reviews = $derived(queue.items.filter((item) => item.review).length);
    const fresh = $derived(queue.items.length - reviews);
    const finished = $derived(queue.items.length === 0 && queue.done > 0);
    // About five minutes for each problem.
    const minutes = $derived(queue.items.length * 5);
    const summary = $derived(
        [
            reviews ? `${reviews} ${reviews === 1 ? 'review' : 'reviews'}` : '',
            fresh ? `${fresh} new` : '',
            minutes ? `about ${minutes} min` : '',
        ]
            .filter(Boolean)
            .join(' · '),
    );
    const phoneItems = $derived(queue.items.filter((item) => item.review));
    const phoneStart = $derived(phoneItems[0]?.url ?? queue.items[0]?.url ?? null);

    const kind = (review: boolean) => (review ? 'Review' : 'New');
</script>

<AppLayout>
    <div class="mb-6 flex flex-wrap items-center gap-3">
        <h1 class="text-3xl font-semibold tracking-[-0.03em] sm:text-4xl">Practice</h1>
        <RoleBadge {role} />
        {#if unlocked > 0}
            <div class="ml-auto">
                <DropdownMenu.Root>
                    <DropdownMenu.Trigger
                        class="inline-flex h-10 items-center gap-2 rounded-lg border bg-card px-4 text-sm font-medium transition-colors hover:bg-muted"
                        data-testid="language-menu"
                    >
                        {languageNames[language] ?? language}
                        <ChevronDown class="size-4 text-muted-foreground" />
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Content align="end" class="w-40">
                        {#each languages as option (option)}
                            <DropdownMenu.Item>
                                {#snippet child({ props })}
                                    <Link {...props} href={`/practice?language=${option}`}>
                                        {languageNames[option] ?? option}
                                    </Link>
                                {/snippet}
                            </DropdownMenu.Item>
                        {/each}
                    </DropdownMenu.Content>
                </DropdownMenu.Root>
            </div>
        {/if}
    </div>

    {#if concepts === 0}
        <!-- No checked problems in the bank yet, so no lesson can open practice. -->
        <section
            class="mx-auto flex max-w-sm flex-col items-center rounded-2xl border bg-card px-8 py-10 text-center"
            data-testid="practice-empty"
        >
            <LanternMascot width={56} />
            <h2 class="mt-5 text-xl font-semibold">No practice problems yet</h2>
            <Link href="/dashboard" class={cn(buttonVariants(), 'mt-6 h-11')}>Continue learning</Link>
        </section>
    {:else if unlocked === 0}
        <section
            class="mx-auto flex max-w-sm flex-col items-center rounded-2xl border bg-card px-8 py-10 text-center"
            data-testid="practice-locked"
        >
            <LanternMascot width={56} />
            <h2 class="mt-5 text-xl font-semibold">Practice opens after your first lesson</h2>
            <p class="mt-2 text-sm text-muted-foreground">
                Finish a lesson to unlock its concept. {concepts} concepts wait for you.
            </p>
            {#if firstLesson}
                <Link href={firstLesson.url} class={cn(buttonVariants(), 'mt-6 h-11')}>Start {firstLesson.title}</Link>
            {/if}
        </section>
    {:else}
        <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
            <section class="rounded-2xl border bg-card p-6 max-md:-mx-1 max-md:p-4" aria-labelledby="queue-title">
                <div class="flex items-center gap-4 pb-6 max-md:hidden">
                    <QueueRing done={queue.done} size={queue.size} />
                    <div class="min-w-0 flex-1">
                        <h2 id="queue-title" class="text-xl font-semibold">Today's queue</h2>
                        <p class="text-sm text-muted-foreground" data-testid="queue-summary">
                            {finished ? 'All done for today.' : summary || 'No problems are ready.'}
                        </p>
                    </div>
                    <LanternMascot width={40} mood={finished ? 'happy' : 'calm'} />
                </div>
                <div class="flex items-center justify-between pb-4 md:hidden">
                    <h2 class="text-lg font-semibold">Today's queue</h2>
                    <span class="inline-flex items-center gap-2 text-[13px] text-muted-foreground tabular-nums">
                        <QueueRing done={queue.done} size={queue.size} diameter={18} />
                        {queue.done} / {queue.size}
                    </span>
                </div>

                {#if finished}
                    <div class="border-t py-10 text-center" data-testid="queue-done">
                        <p class="text-lg font-semibold">You did today's {queue.done} problems.</p>
                        <p class="mt-1 text-sm text-muted-foreground">New problems come tomorrow.</p>
                    </div>
                {:else if queue.items.length === 0}
                    <p class="border-t py-10 text-center text-sm text-muted-foreground">
                        No checked problems are ready in {languageNames[language] ?? language}. Try another language.
                    </p>
                {:else}
                    <ul data-testid="queue">
                        {#each queue.items as item (item.problemId)}
                            <li class="border-t">
                                <Link
                                    href={item.url}
                                    class="flex min-h-14 items-center gap-4 py-3 transition-colors hover:bg-muted/40 max-md:gap-3"
                                    data-testid="queue-item"
                                >
                                    <span
                                        class={cn(
                                            'w-14 flex-none text-[13px] font-medium max-md:hidden',
                                            item.review ? 'text-primary' : 'text-muted-foreground',
                                        )}
                                    >
                                        {kind(item.review)}
                                    </span>
                                    <span class="flex min-w-0 flex-1 flex-col md:block">
                                        <span
                                            class={cn(
                                                'text-[13px] md:hidden',
                                                item.review ? 'text-primary' : 'text-muted-foreground',
                                            )}
                                        >
                                            {kind(item.review)} · {conceptName(item.concepts[0] ?? '')}
                                        </span>
                                        <span class="truncate text-[15px] font-medium">{item.title}</span>
                                    </span>
                                    {#if item.generated}
                                        <ShieldCheck
                                            class="size-4 flex-none text-success max-md:hidden"
                                            aria-label="AI-generated and verified"
                                        />
                                    {/if}
                                    {#if item.concepts[0]}
                                        <ConceptChip concept={item.concepts[0]} class="max-md:hidden" />
                                    {/if}
                                    <span
                                        class="w-16 flex-none text-right text-[13px] text-muted-foreground max-md:hidden"
                                    >
                                        {item.difficulty}
                                    </span>
                                    <span class="flex-none md:hidden" aria-hidden="true">
                                        {#if item.review}
                                            <Smartphone class="size-4 text-success" />
                                        {:else}
                                            <Monitor class="size-4 text-muted-foreground" />
                                        {/if}
                                    </span>
                                </Link>
                            </li>
                        {/each}
                    </ul>
                    <p
                        class="mt-4 flex items-center gap-2 rounded-xl bg-muted px-4 py-3 text-sm md:hidden"
                        data-testid="phone-note"
                    >
                        <Monitor class="size-4 flex-none text-muted-foreground" />
                        New code problems are easier on a larger screen.
                    </p>
                    <Link
                        href={queue.items[0].url}
                        class={cn(buttonVariants(), 'mt-6 h-12 w-full text-[15px] max-md:hidden')}
                        data-testid="start-practice"
                    >
                        Start practice
                    </Link>
                {/if}
            </section>

            <div class="grid gap-6">
                {#if weakest}
                    <section class="rounded-2xl border bg-card p-5" data-testid="weakest">
                        <p class="text-[13px] text-muted-foreground">Weakest concept</p>
                        <div class="mt-2 flex items-baseline justify-between gap-3">
                            <h2 class="truncate text-lg font-semibold">{conceptName(weakest.concept)}</h2>
                            <span class="text-xl font-semibold tabular-nums">{formatRating(weakest.rating)}</span>
                        </div>
                        <div class="mt-3 h-1.5 overflow-hidden rounded-full bg-muted">
                            <div
                                class="h-full rounded-full bg-primary"
                                style="width: {ratingWidth(weakest.rating)}%"
                            ></div>
                        </div>
                        <Link
                            href="/practice/skills"
                            class={cn(buttonVariants({ variant: 'secondary' }), 'mt-4 h-10 w-full')}
                        >
                            View skill map
                        </Link>
                    </section>
                {/if}
                <section class="rounded-2xl border bg-card p-5" data-testid="generate-card">
                    <p class="text-[13px] text-muted-foreground">
                        {features.generate
                            ? 'Tested in the sandbox before you see it.'
                            : 'Generated problems are not available yet.'}
                    </p>
                    {#if features.generate}
                        <Link
                            href={`/practice/generate?language=${language}`}
                            class={cn(buttonVariants({ variant: 'secondary' }), 'mt-3 h-10 w-full')}
                        >
                            <Sparkles class="size-4 text-primary" />
                            Generate a problem
                        </Link>
                    {:else}
                        <Button variant="secondary" class="mt-3 h-10 w-full" disabled>
                            <Sparkles class="size-4" />
                            Generate a problem
                        </Button>
                    {/if}
                </section>
            </div>
        </div>

        {#if phoneStart && !finished}
            <div class="sticky bottom-0 z-20 -mx-4 mt-6 border-t bg-background/95 px-4 py-4 backdrop-blur md:hidden">
                <Link
                    href={phoneStart}
                    class={cn(buttonVariants(), 'h-12 w-full text-[15px]')}
                    data-testid="phone-start"
                >
                    {phoneItems.length
                        ? `Start ${phoneItems.length} ${phoneItems.length === 1 ? 'review' : 'reviews'}`
                        : 'Start practice'}
                </Link>
            </div>
        {/if}
    {/if}
</AppLayout>
