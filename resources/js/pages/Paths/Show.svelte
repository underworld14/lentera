<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { Check, ChevronDown, ChevronLeft } from '@lucide/svelte';

    import { Badge } from '@/components/ui/badge';
    import { buttonVariants } from '@/components/ui/button';
    import PathCharacter from '@/components/progress/PathCharacter.svelte';
    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { pathBand, pathRole } from '@/lib/pathArt';
    import { cn } from '@/lib/utils';
    import type { NextLesson, PathCourse, PathSummary } from '@/types/path';

    let { path, next }: { path: PathSummary; next: NextLesson | null } = $props();

    let showDone = $state(false);

    const doneCourses = $derived(path.courses.filter((c) => c.state === 'done'));
    const pathDone = $derived(path.courses.length > 0 && doneCourses.length === path.courses.length);
    const band = $derived(pathBand(path.id));
    const shown = $derived(showDone ? path.courses : path.courses.filter((c) => c.state !== 'done'));
    const doneNames = $derived(
        doneCourses
            .slice(0, 4)
            .map((c) => c.title)
            .join(', ') + (doneCourses.length > 4 ? '…' : ''),
    );

    function plural(n: number, word: string): string {
        return `${n.toLocaleString('en-US')} ${word}${n === 1 ? '' : 's'}`;
    }

    function meta(course: PathCourse): string {
        const lessons = plural(course.lessons, 'lesson');
        if (course.state === 'done') return `${lessons} · done`;
        if (course.state === 'current' && next) return `${lessons} · lesson ${Number(next.number) || next.number} next`;
        if (course.done > 0) return `${lessons} · ${course.done} done`;
        return lessons;
    }
</script>

<AppLayout width="max-w-[832px]">
    <div class="flex flex-col gap-8">
        <section class="flex flex-col gap-4">
            <Link
                href="/paths"
                class="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
            >
                <ChevronLeft class="size-4" aria-hidden="true" />
                Career paths
            </Link>
            <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:gap-6">
                <div
                    aria-hidden="true"
                    class="flex size-26 flex-none items-center justify-center rounded-2xl sm:size-30"
                    style:background={band.bg}
                >
                    <PathCharacter
                        role={pathRole(path.id)}
                        accent={band.line}
                        mood={pathDone ? 'happy' : 'calm'}
                        class="mt-2 w-22 sm:w-25"
                    />
                </div>
                <div class="flex min-w-0 flex-col gap-2">
                    <h1 class="text-3xl leading-[1.15] font-semibold tracking-[-0.02em] sm:text-[34px]">
                        {path.title}
                    </h1>
                    <span class="text-sm text-muted-foreground">
                        {plural(path.courses.length, 'course')} · {plural(path.lessons, 'lesson')}
                    </span>
                </div>
            </div>
            <div class="flex flex-wrap items-center gap-4">
                <div
                    role="progressbar"
                    aria-label="Path progress"
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={path.percent}
                    class="h-1.5 min-w-60 flex-[1_1_240px] overflow-hidden rounded-full bg-muted"
                >
                    <div class="h-full rounded-full bg-ring" style:width={`${path.percent}%`}></div>
                </div>
                <span class="text-sm text-muted-foreground tabular-nums">
                    {path.doneCourses} / {path.courses.length} courses
                </span>
                {#if next}
                    <Link href={`/courses/${next.course}/lessons/${next.id}`} class={buttonVariants()}>
                        Continue lesson {Number(next.number) || next.number}
                    </Link>
                {:else if path.courses.length}
                    <Badge class="h-9 px-3">Path done</Badge>
                {/if}
            </div>
        </section>

        <section aria-label="Courses in this path" class="rounded-xl bg-card py-2 shadow-sm">
            {#if doneCourses.length}
                <button
                    type="button"
                    aria-expanded={showDone}
                    onclick={() => (showDone = !showDone)}
                    class={cn(
                        'flex h-15 w-full items-center gap-4 px-6 text-left text-[15px] hover:bg-muted/60',
                        shown.length && 'border-b',
                    )}
                >
                    <span
                        class="flex size-7 flex-none items-center justify-center rounded-full bg-success-bg text-success"
                    >
                        <Check class="size-4" strokeWidth={2.5} aria-hidden="true" />
                    </span>
                    <span class="flex-1 font-medium">{plural(doneCourses.length, 'course')} done</span>
                    <span class="hidden min-w-0 truncate text-[13px] text-muted-foreground sm:block">{doneNames}</span>
                    <ChevronDown
                        class={cn(
                            'size-4 flex-none text-muted-foreground transition-transform motion-reduce:transition-none',
                            showDone && 'rotate-180',
                        )}
                        aria-hidden="true"
                    />
                </button>
            {/if}
            {#if shown.length}
                <ol class="relative pt-2">
                    {#if shown.length > 1}
                        <span aria-hidden="true" class="absolute top-[38px] bottom-[30px] left-[45px] w-0.5 bg-border"
                        ></span>
                    {/if}
                    {#each shown as course (course.slug)}
                        <li class="relative">
                            <Link
                                href={`/courses/${course.slug}`}
                                aria-current={course.state === 'current' ? 'step' : undefined}
                                class={cn(
                                    'mx-2 flex min-h-16 items-center gap-4 rounded-[10px] px-6 py-2',
                                    course.state === 'current' ? 'bg-accent' : 'hover:bg-muted/60',
                                )}
                            >
                                <span
                                    class={cn(
                                        'relative z-[1] flex size-7 flex-none items-center justify-center rounded-full',
                                        course.state === 'done' &&
                                            'bg-success-bg text-success shadow-[0_0_0_4px_var(--card)]',
                                        course.state === 'current' &&
                                            'bg-primary shadow-[0_0_0_4px_var(--card),0_0_0_9px_var(--accent)]',
                                        course.state === 'todo' &&
                                            'bg-card shadow-[inset_0_0_0_2px_var(--border),0_0_0_4px_var(--card)]',
                                        course.state === 'started' && 'shadow-[0_0_0_4px_var(--card)]',
                                    )}
                                    style:background={course.state === 'started'
                                        ? `conic-gradient(var(--ring) ${course.percent}%, var(--muted) 0)`
                                        : undefined}
                                >
                                    {#if course.state === 'done'}
                                        <Check class="size-4" strokeWidth={2.5} aria-hidden="true" />
                                    {/if}
                                </span>
                                <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                                    <span
                                        class={cn(
                                            'text-[15px]',
                                            course.state === 'current' && 'font-semibold',
                                            (course.state === 'done' || course.state === 'started') && 'font-medium',
                                            course.state === 'todo' && 'text-muted-foreground',
                                        )}
                                    >
                                        {course.title}
                                    </span>
                                    <span class="text-[13px] text-muted-foreground">{meta(course)}</span>
                                </span>
                                {#if course.state === 'current'}
                                    <LanternMascot width={40} />
                                {:else if course.state === 'started'}
                                    <span class="text-[13px] text-muted-foreground tabular-nums">
                                        {course.percent}%
                                    </span>
                                {/if}
                            </Link>
                        </li>
                    {/each}
                </ol>
            {/if}
        </section>
    </div>
</AppLayout>
