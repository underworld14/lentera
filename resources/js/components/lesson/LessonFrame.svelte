<script lang="ts">
    import { Link, page, router } from '@inertiajs/svelte';
    import { ArrowRight, Check, ChevronLeft, ExternalLink, VideoOff } from '@lucide/svelte';
    import { tick, type Snippet } from 'svelte';

    import LessonHeader from '@/components/lesson/LessonHeader.svelte';
    import AskTutorButton from '@/components/tutor/AskTutorButton.svelte';
    import TutorPanel from '@/components/tutor/TutorPanel.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { codeColors } from '@/lib/code-colors';
    import { cn } from '@/lib/utils';
    import { taskLists } from '@/lib/task-lists';
    import type { CourseChapter, LessonLink, LessonVideo } from '@/types/course';

    let {
        course,
        lesson,
        videos,
        chapter,
        previous,
        next,
        answers = null,
        canComplete = true,
        cannotCompleteText = '',
        needsPassText = 'Pass the challenge to complete this lesson.',
        children,
        aside,
        pane,
    }: {
        course: { slug: string; title: string };
        lesson: {
            id: string;
            title: string;
            chapterTitle?: string;
            html: string;
            done: boolean;
            needsPass?: boolean;
            referenceMissing?: boolean;
        };
        videos: LessonVideo[];
        chapter: CourseChapter;
        previous: LessonLink | null;
        next: LessonLink | null;
        answers?: number[] | null;
        canComplete?: boolean;
        // cannotCompleteText says why Complete lesson is off.
        cannotCompleteText?: string;
        needsPassText?: string;
        children?: Snippet;
        // A side panel, such as the check panel of a project lesson. The text
        // stays at reading width and the panel is next to it on a wide screen.
        aside?: Snippet;
        // The questions of a quiz. On a wide screen they are in a sticky pane
        // next to the text, with Complete lesson under them. On a narrow
        // screen they are under the text.
        pane?: Snippet;
    } = $props();

    const wide = $derived(Boolean(aside || pane));

    let completing = $state(false);
    let tutorOpen = $state(false);
    let tutor = $state<TutorPanel | null>(null);
    let tutorButton = $state<AskTutorButton | null>(null);
    // selection is the lesson text that the learner selected for the tutor.
    let selection = $state('');
    let article = $state<HTMLElement | null>(null);
    let selectedRange: Range | null = null;

    const tutorChips = $derived([
        { label: lesson.chapterTitle || lesson.title },
        ...(selection ? [{ label: 'Selected text', tone: 'accent' as const }] : []),
    ]);

    // The CSS highlight keeps the selected text marked when the focus goes to
    // the tutor field and the browser selection goes away.
    function readSelection() {
        const range = window.getSelection()?.rangeCount ? window.getSelection()!.getRangeAt(0) : null;
        const text = range?.toString().trim() ?? '';
        if (!range || !text || !article?.contains(range.commonAncestorContainer)) return;
        selection = text.slice(0, 4000);
        selectedRange = range.cloneRange();
        if (tutorOpen) highlight();
    }

    function highlight() {
        if (selectedRange && 'highlights' in CSS) CSS.highlights.set('tutor-selection', new Highlight(selectedRange));
    }

    $effect(() => {
        const onChange = () => readSelection();
        document.addEventListener('selectionchange', onChange);
        return () => document.removeEventListener('selectionchange', onChange);
    });

    function clearSelection() {
        selection = '';
        selectedRange = null;
        if ('highlights' in CSS) CSS.highlights.delete('tutor-selection');
    }

    function tutorContext() {
        const text = selection;
        clearSelection();
        return text ? { selection: text } : {};
    }

    async function toggleTutor() {
        tutorOpen = !tutorOpen;
        if (!tutorOpen) {
            clearSelection();
            tutorButton?.focus();
            return;
        }
        highlight();
        await tick();
        tutor?.focus();
    }

    // ask opens the tutor and sends a question, such as the Explain button
    // of a wrong quiz answer.
    export async function ask(question: string) {
        if (!tutorOpen) await toggleTutor();
        tutor?.ask(question);
    }

    const courseHref = $derived(`/courses/${course.slug}`);
    const lessonHref = (id: string) => `${courseHref}/lessons/${id}`;
    const afterHref = $derived(next ? lessonHref(next.id) : courseHref);
    const completeError = $derived((page.props.errors as Record<string, string> | undefined)?.answers);

    function complete() {
        completing = true;
        // The server redirects to the next lesson, or to the course page.
        // A post keeps the page state by default, and the next lesson can use
        // this same page, so it would show the answers of this lesson. Keep
        // the state only when the server sends errors back.
        router.post(`${lessonHref(lesson.id)}/completion`, answers ? { answers } : {}, {
            preserveState: 'errors',
            onFinish: () => (completing = false),
        });
    }
</script>

{#snippet tutorPanel()}
    {#key `${course.slug}/${lesson.id}`}
        <TutorPanel
            bind:this={tutor}
            courseSlug={course.slug}
            lessonId={lesson.id}
            chips={tutorChips}
            context={tutorContext}
            suggestions={selection ? ['Explain the selected text'] : ['Give me a short summary']}
            onclose={toggleTutor}
            class="h-full"
        />
    {/key}
{/snippet}

{#snippet previousLink(className: string)}
    {#if previous}
        <Link
            href={lessonHref(previous.id)}
            class={cn(buttonVariants({ variant: 'outline' }), 'size-12 sm:h-10 sm:w-auto', className)}
            aria-label={`Previous lesson: ${previous.title}`}
        >
            <ChevronLeft class="size-5 sm:size-4" />
            <span class="hidden sm:inline">Previous</span>
        </Link>
    {:else}
        <span class={cn('hidden sm:block', className)}></span>
    {/if}
{/snippet}

{#snippet lessonNav()}
    {#if completeError}
        <p role="alert" class="mt-6 text-sm text-destructive">{completeError}</p>
    {/if}

    <nav
        aria-label="Lesson"
        class={cn(
            'fixed inset-x-0 bottom-0 z-30 flex flex-wrap gap-2 border-t bg-card px-4 pt-3 pb-6',
            'sm:static sm:mt-10 sm:flex-nowrap sm:justify-between sm:gap-3 sm:border-t sm:bg-transparent sm:px-0 sm:pt-6 sm:pb-0',
            pane && '@4xl:mt-6 @4xl:flex-col @4xl:items-stretch @4xl:border-t-0 @4xl:pt-0',
        )}
    >
        {@render previousLink(pane ? '@4xl:hidden' : '')}

        {#if lesson.done}
            <Link
                href={afterHref}
                class={cn(buttonVariants(), 'h-12 flex-1 text-[15px] sm:h-10 sm:flex-none sm:text-sm')}
            >
                <Check class="size-4" />
                {next ? 'Next lesson' : 'Back to course'}
                <ArrowRight class="size-4" />
            </Link>
        {:else if lesson.needsPass}
            <p class="text-[13px] text-muted-foreground max-sm:hidden" data-testid="needs-pass">
                {needsPassText}
            </p>
            <Link
                href={afterHref}
                class={cn(
                    buttonVariants({ variant: 'outline' }),
                    'h-12 flex-1 text-[15px] sm:h-10 sm:flex-none sm:text-sm',
                )}
            >
                {next ? 'Skip for now' : 'Back to course'}
                <ArrowRight class="size-4" />
            </Link>
        {:else}
            {#if !canComplete && cannotCompleteText}
                <p
                    class="text-[13px] text-muted-foreground max-sm:order-first max-sm:w-full"
                    data-testid="cannot-complete"
                >
                    {cannotCompleteText}
                </p>
            {/if}
            <Button
                type="button"
                class="h-12 flex-1 text-[15px] sm:h-10 sm:flex-none sm:text-sm"
                disabled={completing || !canComplete}
                onclick={complete}
            >
                Complete lesson
                <Check class="size-4 max-sm:hidden" />
            </Button>
        {/if}
    </nav>
{/snippet}

<AppLayout width={wide ? 'max-w-[1180px]' : 'max-w-[712px]'} panel={tutorPanel} panelOpen={tutorOpen}>
    {#snippet header({ openSearch }: { openSearch: () => void })}
        <LessonHeader {course} {lesson} {chapter} {openSearch}>
            {#snippet actions()}
                <AskTutorButton bind:this={tutorButton} open={tutorOpen} onclick={toggleTutor} />
            {/snippet}
        </LessonHeader>
    {/snippet}

    <!-- The reader page has 20px side space on a phone. The app shell gives 16px. -->
    <!-- The pane or the side panel goes next to the text when the content area
         is wide, not the window: an open tutor panel takes part of the window. -->
    <div class="@container">
        <div class={cn('px-1 pb-32 sm:px-0 sm:pb-16', wide && '@4xl:flex @4xl:items-start @4xl:gap-10')}>
            <div class={cn(wide && 'min-w-0 @4xl:max-w-[640px] @4xl:flex-1')}>
                <h1
                    class="mb-[18px] text-[28px] leading-[1.15] font-semibold tracking-[-0.02em] sm:mb-6 sm:text-[34px]"
                >
                    {lesson.title}
                </h1>

                {#each videos as video, i (`${i}-${video.src}`)}
                    <figure class="mb-6 sm:mb-8">
                        {#if video.source === 'file'}
                            <!-- Course videos have no caption files. -->
                            <!-- svelte-ignore a11y_media_has_caption -->
                            <video
                                controls
                                preload="metadata"
                                src={video.src}
                                title={video.title}
                                class="aspect-video w-full rounded-xl bg-[#1C1917]"
                            ></video>
                        {:else if video.source === 'drive'}
                            <iframe
                                src={video.src}
                                title={video.title || 'Lesson video'}
                                allow="autoplay; fullscreen"
                                allowfullscreen
                                loading="lazy"
                                referrerpolicy="no-referrer"
                                class="aspect-video w-full rounded-xl border-0 bg-[#1C1917]"
                            ></iframe>
                        {:else if video.source === 'link'}
                            <div
                                class="flex aspect-video w-full flex-col items-center justify-center gap-3 rounded-xl border bg-muted/50 px-6 text-center"
                                data-testid="video-link"
                            >
                                <p class="text-sm font-medium">This video plays on another site.</p>
                                <a
                                    href={video.src}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    class={buttonVariants({ variant: 'outline' })}
                                >
                                    Open the video
                                    <ExternalLink class="size-4" aria-hidden="true" />
                                </a>
                            </div>
                        {:else}
                            <div
                                class="flex aspect-video w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed bg-muted/50 px-6 text-center"
                                data-testid="video-missing"
                            >
                                <VideoOff class="size-6 text-muted-foreground" aria-hidden="true" />
                                <p class="text-sm font-medium">Video not available</p>
                                <p class="text-xs text-muted-foreground">Read the lesson text below.</p>
                            </div>
                        {/if}
                        {#if video.title}
                            <figcaption class="mt-2 text-sm text-muted-foreground">{video.title}</figcaption>
                        {/if}
                    </figure>
                {/each}

                <!-- The server renders this HTML with goldmark without raw HTML (render.HTML). -->
                <article
                    bind:this={article}
                    class="lesson-prose"
                    data-testid="lesson-text"
                    {@attach taskLists(`${course.slug}/${lesson.id}`)}
                    {@attach codeColors(lesson.html)}
                >
                    {@html lesson.html}
                </article>

                {@render children?.()}

                {#if pane}
                    <!-- On a wide screen, Previous stays under the text. Complete lesson is in the pane. -->
                    {#if previous}
                        <div class="mt-10 hidden border-t pt-6 @4xl:block">
                            {@render previousLink('')}
                        </div>
                    {/if}
                {:else}
                    {@render lessonNav()}
                {/if}
            </div>

            {#if pane}
                <!-- A focus ring at the edge of the scroll area needs the 4px of room. -->
                <div
                    class="mt-8 flex-none @4xl:sticky @4xl:top-24 @4xl:-mx-1 @4xl:mt-0 @4xl:max-h-[calc(100dvh-7rem)] @4xl:w-[400px] @4xl:overflow-y-auto @4xl:px-1 @4xl:pb-1 @6xl:w-[440px]"
                    data-testid="quiz-pane"
                >
                    {@render pane()}
                    {@render lessonNav()}
                </div>
            {/if}

            {#if aside}
                <aside
                    class="mt-10 flex-none rounded-xl border bg-card p-6 @4xl:sticky @4xl:top-24 @4xl:mt-0 @4xl:w-[400px] @6xl:w-[440px]"
                >
                    {@render aside()}
                </aside>
            {/if}
        </div>
    </div>
</AppLayout>
