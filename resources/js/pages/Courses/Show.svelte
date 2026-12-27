<script lang="ts">
    import { Link, useRemember } from '@inertiajs/svelte';
    import { BookOpen, Check } from '@lucide/svelte';
    import { tick } from 'svelte';

    import Kampung from '@/components/progress/Kampung.svelte';
    import { Badge } from '@/components/ui/badge';
    import { buttonVariants } from '@/components/ui/button';
    import * as Card from '@/components/ui/card';
    import { Progress } from '@/components/ui/progress';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { languages } from '@/lib/languages';
    import { reveal } from '@/lib/reveal';
    import { cn } from '@/lib/utils';
    import type { CourseChapter, CourseLesson, CourseSummary } from '@/types/course';

    let {
        course,
        chapters,
        current,
        total,
        done,
    }: {
        course: CourseSummary;
        chapters: CourseChapter[];
        current: CourseLesson | null;
        total: number;
        done: number;
    } = $props();

    const kindLabels: Record<string, string> = {
        reading: 'Reading',
        quiz: 'Quiz',
        challenge: 'Challenge',
        project: 'Project',
        mixed: 'Reading and quiz',
    };

    // The history entry keeps the chapter, so the Back button of the browser shows it again.
    const view = useRemember<{ chapter: number | null }>({ chapter: null }, 'chapter');
    let list = $state<HTMLElement | null>(null);

    const shown = $derived(
        chapters.find((ch) => ch.number === view.chapter) ??
            chapters.find((ch) => ch.state === 'current') ??
            chapters[0],
    );
    const language = $derived(languages[course.language]?.name);

    async function pick(chapter: number) {
        view.chapter = chapter;
        await tick();
        reveal(list);
    }

    function count(n: number, word: string): string {
        return `${n} ${word}${n === 1 ? '' : 's'}`;
    }

    function lessonNumber(lesson: CourseLesson): string | number {
        return Number(lesson.number) || lesson.number;
    }

    function lessonHref(id: string): string {
        return `/courses/${course.slug}/lessons/${id}`;
    }
</script>

<AppLayout width="max-w-[912px]">
    <div class="flex flex-col gap-8">
        <section class="flex flex-col gap-4">
            <div class="flex items-center gap-2 text-sm text-muted-foreground">
                {#if language}
                    <Badge variant="secondary" class="h-[26px] gap-1 px-2.5">
                        <BookOpen class="size-3.5" />
                        {language}
                    </Badge>
                {/if}
                <span>{count(chapters.length, 'chapter')} · {count(total, 'lesson')}</span>
            </div>
            <h1 class="text-3xl leading-[1.1] font-semibold tracking-[-0.02em] sm:text-4xl">{course.title}</h1>
            <div class="flex flex-wrap items-center gap-4">
                <Progress
                    value={done}
                    max={Math.max(total, 1)}
                    class="h-1.5 min-w-60 flex-[1_1_240px] [&_[data-slot=progress-indicator]]:bg-ring"
                    aria-label="Course progress"
                />
                <span class="text-sm text-muted-foreground tabular-nums">{done} / {total} done</span>
                {#if current}
                    <Link href={lessonHref(current.id)} class={buttonVariants()}>
                        {done > 0 ? 'Continue' : 'Start'} lesson {lessonNumber(current)}
                    </Link>
                {:else}
                    <Badge variant="secondary" class="h-[26px] px-2.5">Course done</Badge>
                    <Link href="/dashboard" class={buttonVariants()}>See what is next</Link>
                {/if}
            </div>
        </section>

        <section aria-label="Chapters" class="overflow-hidden rounded-xl shadow-sm">
            <Kampung
                {chapters}
                selected={shown?.number}
                onpick={pick}
                label={`Chapters of ${course.title}`}
                seenKey={`lentera:kampung:${course.slug}`}
            />
        </section>

        {#if shown}
            <Card.Root id="lessons" bind:ref={list} class="scroll-mt-20 gap-0 overflow-hidden py-0">
                <div class="flex h-14 items-center gap-3.5 border-b px-5">
                    <h2 class="flex-1 text-base font-semibold">{shown.number}. {shown.title}</h2>
                    <span class="text-[13px] text-muted-foreground tabular-nums">
                        {shown.done} / {shown.lessons.length}
                    </span>
                </div>
                <ol class="flex flex-col py-1.5">
                    {#each shown.lessons as lesson (lesson.id)}
                        {@const rowClass = cn(
                            'mx-2 flex h-14 items-center gap-3.5 rounded-[10px] px-3 text-[15px] sm:h-12 sm:px-5',
                            lesson.state === 'current' && 'bg-accent font-semibold',
                            lesson.state === 'upcoming' && 'text-muted-foreground hover:text-foreground',
                            'hover:bg-muted',
                        )}
                        <li>
                            <Link
                                href={lessonHref(lesson.id)}
                                class={rowClass}
                                aria-current={lesson.state === 'current' ? 'step' : undefined}
                            >
                                {@render row(lesson)}
                            </Link>
                        </li>
                    {/each}
                </ol>
            </Card.Root>
        {/if}
    </div>
</AppLayout>

{#snippet row(lesson: CourseLesson)}
    <span
        class={cn(
            'flex size-5.5 flex-none items-center justify-center rounded-full',
            lesson.state === 'done' && 'bg-success-bg text-success',
            lesson.state === 'current' && 'bg-card ring-6 ring-ring ring-inset',
            lesson.state === 'upcoming' && 'ring-[1.5px] ring-border ring-inset',
        )}
    >
        {#if lesson.state === 'done'}
            <Check class="size-3.5" aria-hidden="true" /><span class="sr-only">Done</span>
        {:else if lesson.state === 'current'}
            <span class="sr-only">Current</span>
        {/if}
    </span>
    <span class="w-6 flex-none font-mono text-xs text-muted-foreground sm:w-8">{lessonNumber(lesson)}</span>
    <span class="flex min-w-0 flex-1 flex-col sm:flex-row sm:items-center sm:gap-3.5">
        <span class="truncate sm:flex-1">{lesson.title}</span>
        <span class="text-[13px] font-normal text-muted-foreground">{kindLabels[lesson.kind] ?? lesson.kind}</span>
    </span>
{/snippet}
