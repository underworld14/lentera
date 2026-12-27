<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { ChevronLeft, Lock } from '@lucide/svelte';

    import MemoryLamp from '@/components/practice/MemoryLamp.svelte';
    import RoleBadge from '@/components/practice/RoleBadge.svelte';
    import { buttonVariants } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { cn } from '@/lib/utils';
    import { conceptName, formatRating, ratingWidth, type PracticeMemory, type PracticeSkill } from '@/types/practice';

    let {
        role,
        skills,
        weakest,
    }: {
        language: string;
        role: string;
        skills: PracticeSkill[];
        weakest: string | null;
    } = $props();

    const open = $derived(skills.filter((skill) => !skill.locked));
    const locked = $derived(skills.filter((skill) => skill.locked));
    const rated = $derived(open.filter((skill) => skill.rated));
    const mean = $derived(rated.length ? rated.reduce((sum, skill) => sum + skill.rating, 0) / rated.length : null);

    function memoryText(memory: PracticeMemory | null): string {
        if (!memory) return 'Not started';
        if (memory.review) return 'Due today';
        return memory.reviewIn === 1 ? 'Review tomorrow' : `Review in ${memory.reviewIn} days`;
    }
</script>

<AppLayout>
    <Link
        href="/practice"
        class="mb-4 inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
    >
        <ChevronLeft class="size-4" /> Practice
    </Link>
    <div class="flex flex-wrap items-center gap-3">
        <h1 class="text-3xl font-semibold tracking-[-0.03em] sm:text-4xl">Skill map</h1>
        <RoleBadge {role} rating={mean === null ? null : formatRating(mean)} />
        <p class="text-sm text-muted-foreground sm:ml-auto" data-testid="unlocked-count">
            {open.length} of {skills.length} concepts unlocked
        </p>
    </div>
    <p class="mt-2 mb-8 text-sm text-muted-foreground">A lamp dims as you forget. A review lights it again.</p>

    <ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4" data-testid="skills">
        {#each open as skill (skill.concept)}
            {@const isWeakest = skill.concept === weakest}
            <li
                class={cn(
                    'flex min-h-48 flex-col rounded-2xl border bg-card p-5',
                    isWeakest && 'border-primary shadow-[0_0_0_1px_var(--primary)]',
                )}
                data-testid="skill"
                data-concept={skill.concept}
            >
                <div class="flex items-start justify-between gap-2">
                    <h2 class="text-[15px] font-semibold">{conceptName(skill.concept)}</h2>
                    {#if isWeakest}
                        <span class="rounded-md bg-accent px-2 py-0.5 text-xs font-medium text-accent-foreground">
                            Weakest
                        </span>
                    {/if}
                </div>
                <div class="mt-3 flex items-center gap-3">
                    <MemoryLamp strength={skill.memory?.strength ?? null} />
                    <div class="flex flex-col">
                        <p class="flex items-baseline gap-2">
                            <span class="text-3xl font-semibold tracking-[-0.02em] tabular-nums">
                                {formatRating(skill.rating)}
                            </span>
                            <span class="text-[13px] text-muted-foreground">
                                {skill.rated ? 'rating' : 'start rating'}
                            </span>
                        </p>
                        <p
                            class={cn(
                                'text-[13px]',
                                skill.memory?.review ? 'font-medium text-accent-foreground' : 'text-muted-foreground',
                            )}
                            data-testid="memory"
                        >
                            {memoryText(skill.memory)}
                        </p>
                    </div>
                </div>
                <div class="mt-3 h-1.5 overflow-hidden rounded-full bg-muted">
                    <div class="h-full rounded-full bg-primary" style="width: {ratingWidth(skill.rating)}%"></div>
                </div>
                <p class="mt-3 text-[13px] text-muted-foreground">{skill.solved} solved</p>
                {#if skill.memory?.review || (isWeakest && skill.next)}
                    <div class="mt-auto flex flex-col gap-2 pt-4">
                        {#if skill.memory?.review}
                            <Link
                                href={skill.memory.review}
                                class={cn(buttonVariants({ variant: 'outline' }), 'h-10 w-full')}
                                aria-label={`Review ${conceptName(skill.concept).toLowerCase()}`}
                                data-testid="review"
                            >
                                Review
                            </Link>
                        {/if}
                        {#if isWeakest && skill.next}
                            <Link
                                href={skill.next}
                                class={cn(buttonVariants(), 'h-10 w-full')}
                                data-testid="practice-weakest"
                            >
                                Practice {conceptName(skill.concept).toLowerCase()}
                            </Link>
                        {/if}
                    </div>
                {/if}
            </li>
        {/each}
        {#each locked as skill (skill.concept)}
            <li
                class="flex min-h-48 flex-col rounded-2xl border bg-muted/40 p-5"
                data-testid="skill"
                data-concept={skill.concept}
                data-locked="true"
            >
                <div class="flex items-start justify-between gap-2">
                    <h2 class="text-[15px] font-semibold text-muted-foreground">{conceptName(skill.concept)}</h2>
                    <Lock class="size-4 text-muted-foreground" aria-label="Locked" />
                </div>
                {#if skill.lessons[0]}
                    <p class="mt-auto text-[13px] text-muted-foreground">Unlocks after</p>
                    <Link href={skill.lessons[0].url} class="mt-1 text-sm font-medium hover:underline">
                        {skill.lessons[0].title}
                    </Link>
                {:else}
                    <p class="mt-auto text-[13px] text-muted-foreground">No lesson unlocks this concept yet.</p>
                {/if}
            </li>
        {/each}
    </ul>
</AppLayout>
