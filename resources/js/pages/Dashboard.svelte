<script lang="ts">
    import { Link, page } from '@inertiajs/svelte';
    import { ArrowRight, Flame, Target } from '@lucide/svelte';

    import Kampung from '@/components/progress/Kampung.svelte';
    import WeekLamps from '@/components/progress/WeekLamps.svelte';
    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { buttonVariants } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { cn } from '@/lib/utils';
    import type { CourseChapter } from '@/types/course';
    import type { PathCourse, PathSummary } from '@/types/path';
    import type { SharedProps } from '@/types/shared';

    type HomeLesson = {
        course: string;
        courseTitle: string;
        chapterTitle: string;
        id: string;
        title: string;
        kind: string;
        position: number;
        total: number;
        done: number;
    };

    let {
        firstName,
        started,
        next,
        street,
        finished,
        path,
        reviews,
    }: {
        firstName: string;
        started: boolean;
        next: HomeLesson | null;
        // The chapters around the next lesson, or the last ones of the done course.
        street: CourseChapter[];
        // The title of the course that the student just finished.
        finished: string;
        path: PathSummary | null;
        reviews: number;
    } = $props();

    const progress = $derived((page.props as SharedProps).progress ?? null);
    const goalRatio = $derived(progress && progress.goalXp > 0 ? Math.min(progress.todayXp / progress.goalXp, 1) : 0);
    const goalMet = $derived(!!progress && progress.goalXp > 0 && progress.todayXp >= progress.goalXp);
    const chapter = $derived(street.find((ch) => ch.state === 'current'));
    const left = $derived(chapter ? chapter.lessons.length - chapter.done : 0);
    const streetLabel = $derived(
        chapter
            ? `Chapter ${chapter.number}, ${chapter.title}: ${chapter.done} of ${count(chapter.lessons.length, 'lesson')} done`
            : `${finished}: all chapters done`,
    );
    // The list starts at the current course. The open courses that the student jumped over come last.
    const openCourses = $derived.by(() => {
        const courses = path?.courses ?? [];
        const at = Math.max(
            courses.findIndex((c) => c.state === 'current'),
            0,
        );
        return [...courses.slice(at), ...courses.slice(0, at)].filter((c) => c.state !== 'done').slice(0, 4);
    });
    const lessonHref = $derived(next ? `/courses/${next.course}/lessons/${next.id}` : '');

    const radius = 24;
    const circumference = 2 * Math.PI * radius;

    function count(n: number, word: string): string {
        return `${n.toLocaleString('en-US')} ${word}${n === 1 ? '' : 's'}`;
    }

    function courseMeta(course: PathCourse): string {
        if (course.done > 0) return `${course.done} / ${course.lessons}`;
        return count(course.lessons, 'lesson');
    }

    const card = 'rounded-xl bg-card shadow-sm';
</script>

<AppLayout width="max-w-[1120px]">
    {#if !path && !next}
        <section class="mx-auto flex max-w-md flex-col items-center gap-2 py-16 text-center">
            <LanternMascot width={64} mood="sad" />
            <h1 class="mt-4 text-xl font-semibold">No courses yet</h1>
            <p class="text-sm text-muted-foreground">The content folder has no courses. Add them, then reload.</p>
        </section>
    {:else}
        <div class="flex flex-col gap-7">
            {#if !started}
                <h1 class="text-3xl leading-tight font-semibold tracking-[-0.02em]">
                    Hi {firstName}, start here
                </h1>
            {/if}

            <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
                <section aria-labelledby="next-title" class={cn(card, 'overflow-hidden')}>
                    {#if street.length}
                        <Kampung chapters={street} label={streetLabel} />
                    {/if}
                    <div class="flex flex-col gap-2 p-5 sm:p-6">
                        {#if next}
                            {#if finished}
                                <p class="text-[13px] font-medium text-success">You finished {finished}</p>
                            {/if}
                            <svelte:element
                                this={started ? 'h1' : 'h2'}
                                id="next-title"
                                class="text-2xl leading-tight font-semibold tracking-[-0.01em]"
                            >
                                {next.title}
                            </svelte:element>
                            <span class="text-[13px] text-muted-foreground">
                                {next.courseTitle}
                                {#if next.done > 0}· {count(left, 'lesson')} left in {next.chapterTitle}{/if}
                            </span>
                            <Link href={lessonHref} class={cn(buttonVariants({ size: 'lg' }), 'mt-2 w-fit')}>
                                {next.done > 0 ? 'Continue' : `Start lesson ${next.position}`}
                                <ArrowRight aria-hidden="true" />
                            </Link>
                        {:else if path}
                            <svelte:element
                                this={started ? 'h1' : 'h2'}
                                id="next-title"
                                class="text-2xl leading-tight font-semibold tracking-[-0.01em]"
                            >
                                Path done
                            </svelte:element>
                            <span class="text-[13px] text-muted-foreground">
                                You finished all {count(path.courses.length, 'course')} of {path.title}.
                            </span>
                            <Link href="/paths" class={cn(buttonVariants({ size: 'lg' }), 'mt-2 w-fit')}>
                                Choose a path
                                <ArrowRight aria-hidden="true" />
                            </Link>
                        {/if}
                    </div>
                </section>

                {#if progress}
                    <section aria-labelledby="today-title" class={cn(card, 'flex flex-col gap-4 p-5')}>
                        <h2 id="today-title" class="text-[13px] text-muted-foreground">Today</h2>
                        <div class="flex items-center gap-3">
                            <svg
                                width="56"
                                height="56"
                                viewBox="0 0 56 56"
                                class="flex-none -rotate-90"
                                role="img"
                                aria-label={`Daily goal: ${progress.todayXp} of ${progress.goalXp} XP`}
                            >
                                <circle cx="28" cy="28" r={radius} fill="none" class="stroke-muted" stroke-width="6" />
                                <circle
                                    cx="28"
                                    cy="28"
                                    r={radius}
                                    fill="none"
                                    class={goalMet ? 'stroke-success' : 'stroke-ring'}
                                    stroke-width="6"
                                    stroke-linecap="round"
                                    stroke-dasharray={circumference}
                                    stroke-dashoffset={circumference * (1 - goalRatio)}
                                    opacity={goalRatio > 0 ? 1 : 0}
                                />
                            </svg>
                            <span class="flex flex-col">
                                <span class="text-base font-semibold tabular-nums" data-testid="home-goal">
                                    {progress.todayXp} / {progress.goalXp} XP
                                </span>
                                <span class="text-[13px] text-muted-foreground">
                                    {#if goalMet}
                                        Daily goal met
                                    {:else if progress.todayXp > 0}
                                        {progress.goalXp - progress.todayXp} XP to go
                                    {:else}
                                        Daily goal
                                    {/if}
                                </span>
                            </span>
                        </div>
                        <WeekLamps week={progress.week} />
                        <span class="flex items-center gap-2 text-sm text-muted-foreground">
                            <Flame
                                class={cn(
                                    'size-4 flex-none',
                                    progress.streak > 0 && 'fill-primary text-accent-foreground',
                                )}
                                aria-hidden="true"
                            />
                            {#if progress.streak > 0}
                                <span class="text-foreground">{progress.streak}-day streak</span>
                            {:else if !started}
                                Your first lesson starts a streak.
                            {:else}
                                A lesson today starts a new streak.
                            {/if}
                        </span>
                        {#if progress.totalXp > 0}
                            <span class="text-[13px] text-muted-foreground tabular-nums">
                                {progress.totalXp.toLocaleString('en-US')} XP in total
                            </span>
                        {/if}
                        {#if reviews > 0}
                            <div class="flex items-center gap-3 border-t pt-4">
                                <Target class="size-4 flex-none text-muted-foreground" aria-hidden="true" />
                                <span class="flex-1 text-sm">{count(reviews, 'review')} due</span>
                                <Link href="/practice" class={buttonVariants({ variant: 'outline', size: 'sm' })}>
                                    Review
                                </Link>
                            </div>
                        {/if}
                    </section>
                {/if}
            </div>

            {#if path && openCourses.length}
                <section aria-labelledby="path-title" class={cn(card, 'px-6 pt-5 pb-2')}>
                    <div class="flex items-center gap-3 pb-3">
                        <span class="flex min-w-0 flex-1 flex-col">
                            <h2 id="path-title" class="truncate text-base font-semibold">{path.title}</h2>
                            {#if path.doneLessons > 0}
                                <span class="text-[13px] text-muted-foreground tabular-nums">
                                    {path.percent}% done
                                </span>
                            {/if}
                        </span>
                        <Link
                            href={`/paths/${path.id}`}
                            class={cn(buttonVariants({ variant: 'ghost' }), 'text-muted-foreground')}
                        >
                            View path
                        </Link>
                    </div>
                    <ol>
                        {#each openCourses as course (course.slug)}
                            <li class="border-t">
                                <Link
                                    href={`/courses/${course.slug}`}
                                    aria-current={course.state === 'current' ? 'step' : undefined}
                                    class="-mx-3 flex min-h-13 items-center gap-3 rounded-lg px-3 text-[15px] hover:bg-muted/60"
                                >
                                    <span
                                        aria-hidden="true"
                                        class={cn(
                                            'size-[22px] flex-none rounded-full',
                                            course.state === 'current' && 'bg-primary',
                                            course.state === 'todo' && 'shadow-[inset_0_0_0_2px_var(--border)]',
                                        )}
                                        style:background={course.state === 'started'
                                            ? `conic-gradient(var(--ring) ${course.percent}%, var(--muted) 0)`
                                            : undefined}
                                    ></span>
                                    <span
                                        class={cn(
                                            'min-w-0 flex-1 truncate',
                                            course.state === 'current' && 'font-semibold',
                                            course.state === 'todo' && 'text-muted-foreground',
                                        )}
                                    >
                                        {course.title}
                                    </span>
                                    <span class="text-[13px] text-muted-foreground tabular-nums">
                                        {courseMeta(course)}
                                    </span>
                                </Link>
                            </li>
                        {/each}
                    </ol>
                </section>
            {/if}
        </div>
    {/if}
</AppLayout>
