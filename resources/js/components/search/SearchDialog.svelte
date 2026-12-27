<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { BookOpen, CircleHelp, Code, FolderGit2, GraduationCap, Layers, Search } from '@lucide/svelte';
    import { Command } from 'bits-ui';

    import * as Dialog from '@/components/ui/dialog';
    import { searchContent } from '@/lib/search';
    import type { SearchResults } from '@/types/course';

    let { open = $bindable(false) }: { open?: boolean } = $props();

    const noResults: SearchResults = { lessons: [], courses: [] };
    const kindIcons = {
        reading: BookOpen,
        quiz: CircleHelp,
        challenge: Code,
        mixed: Layers,
        project: FolderGit2,
    } as const;
    const itemClass =
        'flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-2 text-sm outline-none data-selected:bg-accent';
    const rowText = 'flex min-w-0 flex-1 flex-col sm:flex-row sm:items-center sm:gap-3';
    const rowMeta = 'truncate text-xs text-muted-foreground sm:flex-none sm:text-[13px]';

    let query = $state('');
    let results = $state<SearchResults>(noResults);
    let status = $state<'idle' | 'loading' | 'error'>('idle');

    const trimmed = $derived(query.trim());
    const empty = $derived(results.lessons.length === 0 && results.courses.length === 0);

    let timer: ReturnType<typeof setTimeout> | undefined;
    let controller: AbortController | undefined;

    function runSearch(value: string) {
        clearTimeout(timer);
        controller?.abort();
        const q = value.trim();
        if (q === '') {
            results = noResults;
            status = 'idle';
            return;
        }
        const current = new AbortController();
        controller = current;
        status = 'loading';
        timer = setTimeout(() => {
            searchContent(q, current.signal)
                .then((found) => {
                    results = found;
                    status = 'idle';
                })
                .catch(() => {
                    if (!current.signal.aborted) {
                        results = noResults;
                        status = 'error';
                    }
                });
        }, 150);
    }

    function reset() {
        query = '';
        runSearch('');
    }

    function visit(href: string) {
        open = false;
        reset();
        router.visit(href);
    }
</script>

<Dialog.Root
    bind:open
    onOpenChange={(value) => {
        if (!value) reset();
    }}
>
    <Dialog.Content
        showCloseButton={false}
        class="top-[72px] translate-y-0 gap-0 overflow-hidden p-0 sm:top-[132px] sm:max-w-[620px]"
    >
        <Dialog.Title class="sr-only">Search</Dialog.Title>
        <Dialog.Description class="sr-only">Find a lesson or a course.</Dialog.Description>
        <Command.Root shouldFilter={false} loop label="Search lessons and courses">
            <div class="flex items-center gap-2.5 border-b px-4">
                <Search class="size-4.5 shrink-0 text-muted-foreground" />
                <Command.Input
                    maxlength={100}
                    bind:value={query}
                    oninput={(event) => runSearch(event.currentTarget.value)}
                    placeholder="Search lessons and courses"
                    class="h-14 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
                />
                <kbd class="hidden rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground sm:block">
                    Esc
                </kbd>
            </div>
            <Command.List class="max-h-[min(60vh,24rem)] overflow-y-auto px-2 pt-1.5 pb-2">
                <Command.Viewport>
                    {#if trimmed === ''}
                        <p class="px-3 py-6 text-center text-sm text-muted-foreground">Type a lesson or course name.</p>
                    {:else if status === 'error'}
                        <p class="px-3 py-6 text-center text-sm text-destructive" role="alert">
                            The search did not work. Try again.
                        </p>
                    {:else if status === 'idle' && empty}
                        <div class="flex flex-col gap-1 px-3 py-4" role="status">
                            <p class="text-[15px] font-semibold">No results for “{trimmed}”</p>
                            <p class="text-[13px] text-muted-foreground">Check the spelling, or try a shorter word.</p>
                        </div>
                    {/if}

                    {#if results.lessons.length > 0}
                        <Command.Group value="lessons">
                            <Command.GroupHeading class="px-3 pt-2.5 pb-1 text-xs text-muted-foreground">
                                Lessons
                            </Command.GroupHeading>
                            <Command.GroupItems>
                                {#each results.lessons as lesson (`${lesson.courseSlug}/${lesson.id}`)}
                                    {@const Icon = kindIcons[lesson.kind as keyof typeof kindIcons] ?? BookOpen}
                                    <Command.Item
                                        value={`lesson/${lesson.courseSlug}/${lesson.id}`}
                                        class={itemClass}
                                        onSelect={() => visit(`/courses/${lesson.courseSlug}/lessons/${lesson.id}`)}
                                    >
                                        <Icon class="size-4 shrink-0 text-muted-foreground" />
                                        <span class={rowText}>
                                            <span class="truncate sm:flex-1">{lesson.title}</span>
                                            <span class={rowMeta}>{lesson.courseTitle} · {lesson.number}</span>
                                        </span>
                                    </Command.Item>
                                {/each}
                            </Command.GroupItems>
                        </Command.Group>
                    {/if}

                    {#if results.courses.length > 0}
                        <Command.Group value="courses">
                            <Command.GroupHeading class="px-3 pt-2.5 pb-1 text-xs text-muted-foreground">
                                Courses
                            </Command.GroupHeading>
                            <Command.GroupItems>
                                {#each results.courses as course (course.slug)}
                                    <Command.Item
                                        value={`course/${course.slug}`}
                                        class={itemClass}
                                        onSelect={() => visit(`/courses/${course.slug}`)}
                                    >
                                        <GraduationCap class="size-4 shrink-0 text-muted-foreground" />
                                        <span class={rowText}>
                                            <span class="truncate sm:flex-1">{course.title}</span>
                                            <span class={rowMeta}>
                                                {course.lessons}
                                                {course.lessons === 1 ? 'lesson' : 'lessons'}
                                            </span>
                                        </span>
                                    </Command.Item>
                                {/each}
                            </Command.GroupItems>
                        </Command.Group>
                    {/if}
                </Command.Viewport>
            </Command.List>
            <div class="hidden items-center gap-4 border-t px-4 py-2.5 text-xs text-muted-foreground sm:flex">
                <span><kbd class="font-mono">↑ ↓</kbd> move</span>
                <span><kbd class="font-mono">Enter</kbd> open</span>
                <span><kbd class="font-mono">Esc</kbd> close</span>
            </div>
        </Command.Root>
    </Dialog.Content>
</Dialog.Root>
