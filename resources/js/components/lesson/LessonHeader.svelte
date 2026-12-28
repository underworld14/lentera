<script lang="ts">
    import { Link, page } from '@inertiajs/svelte';
    import { Check, ChevronDown, ChevronLeft, Search } from '@lucide/svelte';
    import type { Snippet } from 'svelte';

    import DailyGoal from '@/components/progress/DailyGoal.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import ThemeToggle from '@/components/shell/ThemeToggle.svelte';
    import * as DropdownMenu from '@/components/ui/dropdown-menu';
    import { cn } from '@/lib/utils';
    import type { CourseChapter } from '@/types/course';
    import type { SharedProps } from '@/types/shared';

    // The header of a lesson page. The chapter and lesson titles open a menu of
    // the lessons in the chapter. actions are more buttons, such as Ask tutor.
    let {
        course,
        lesson,
        chapter,
        openSearch,
        actions,
    }: {
        course: { slug: string; title: string };
        lesson: { id: string; title: string };
        chapter: CourseChapter;
        openSearch: () => void;
        actions?: Snippet;
    } = $props();

    const progress = $derived((page.props as SharedProps).progress ?? null);
    const position = $derived(chapter.lessons.findIndex((l) => l.id === lesson.id) + 1);
    const total = $derived(chapter.lessons.length);
    const iconButton =
        'inline-flex size-10 flex-none items-center justify-center rounded-lg text-muted-foreground transition-[background-color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-[.97] motion-reduce:active:scale-100 max-sm:size-11';
</script>

<header
    class="sticky top-0 z-40 flex h-14 flex-none items-center gap-2 border-b bg-card px-2 sm:gap-3 sm:px-4"
    data-testid="lesson-header"
>
    <Link href="/dashboard" class={cn(iconButton, 'text-foreground max-sm:hidden')} aria-label="Home">
        <LenteraLogo size={22} />
    </Link>
    <span aria-hidden="true" class="h-6 w-px flex-none bg-border max-sm:hidden"></span>
    <Link href={`/courses/${course.slug}`} class={iconButton} aria-label="Back to course">
        <ChevronLeft class="size-5 sm:size-4" />
    </Link>
    <div class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="flex min-w-0 text-xs text-muted-foreground">
            <span class="truncate">{course.title}</span>
            <span class="flex-none whitespace-pre tabular-nums sm:hidden"> · {position} / {total}</span>
        </span>
        <DropdownMenu.Root>
            <DropdownMenu.Trigger
                class="-mx-1.5 inline-flex max-w-full min-w-0 items-center gap-1 self-start rounded-md px-1.5 text-sm font-semibold transition-colors hover:bg-muted data-[state=open]:bg-muted"
                data-testid="lesson-menu"
            >
                {#if chapter.title !== lesson.title}
                    <!-- A phone or tablet has room for one title only. The big shrink value cuts
                         the chapter title before the lesson title. -->
                    <span class="min-w-6 shrink-[99999] truncate max-lg:hidden">{chapter.title}</span>
                    <span class="flex-none max-lg:hidden">-</span>
                {/if}
                <span class="truncate">{lesson.title}</span>
                <ChevronDown class="size-4 flex-none text-muted-foreground" aria-hidden="true" />
            </DropdownMenu.Trigger>
            <DropdownMenu.Content
                align="start"
                sideOffset={10}
                class="w-[min(360px,calc(100vw-16px))] max-h-[min(440px,var(--bits-dropdown-menu-content-available-height))]"
            >
                {#each chapter.lessons as item (item.id)}
                    {@const open = item.id === lesson.id}
                    <DropdownMenu.Item class={cn('h-10 gap-3 px-2', open && 'bg-muted font-semibold')}>
                        {#snippet child({ props })}
                            <Link
                                {...props}
                                href={`/courses/${course.slug}/lessons/${item.id}`}
                                aria-current={open ? 'page' : undefined}
                            >
                                <span
                                    class={cn(
                                        'flex size-5 flex-none items-center justify-center rounded-full',
                                        item.state === 'done' && 'bg-success-bg text-success',
                                        item.state === 'current' && 'bg-card ring-5 ring-ring ring-inset',
                                        item.state === 'upcoming' && 'ring-1 ring-border ring-inset',
                                    )}
                                >
                                    {#if item.state === 'done'}
                                        <Check class="size-3" strokeWidth={2.5} aria-hidden="true" />
                                        <span class="sr-only">Done</span>
                                    {/if}
                                </span>
                                <span class="w-7 flex-none font-mono text-xs text-muted-foreground">{item.number}</span>
                                <span class="min-w-0 flex-1 truncate">{item.title}</span>
                            </Link>
                        {/snippet}
                    </DropdownMenu.Item>
                {/each}
            </DropdownMenu.Content>
        </DropdownMenu.Root>
    </div>
    <span class="mr-1 text-[13px] text-muted-foreground tabular-nums max-sm:hidden">{position} / {total}</span>
    {@render actions?.()}
    <button type="button" class={iconButton} aria-label="Search" onclick={openSearch}>
        <Search class="size-5 sm:size-4" />
    </button>
    <ThemeToggle class="max-sm:hidden" />
    {#if progress}
        <div class="mr-2 sm:mr-0"><DailyGoal {progress} short /></div>
    {/if}
</header>
