<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { ArrowRight, Check, Flag } from '@lucide/svelte';

    import { buttonVariants } from '@/components/ui/button';
    import PathCharacter from '@/components/progress/PathCharacter.svelte';
    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { languages } from '@/lib/languages';
    import { pathBand, pathRole } from '@/lib/pathArt';
    import { cn } from '@/lib/utils';
    import type { PathCard, PathCourse } from '@/types/path';

    let { paths, shared }: { paths: PathCard[]; shared: PathCourse[] } = $props();

    // The lit part of the trail is the lantern flame color.
    const flame = '#F2A324';

    const sharedDone = $derived(shared.filter((c) => c.state === 'done').length);

    // The trail is a wave across the band. x and y are percent of the track.
    function spot(t: number): { x: number; y: number } {
        return { x: t * 100, y: 50 - 34 * Math.sin(t * Math.PI * 3) };
    }

    function stop(i: number, count: number): { x: number; y: number } {
        return spot(count < 2 ? 0 : i / (count - 1));
    }

    function trail(to: number): string {
        const steps = Math.max(1, Math.round(to * 90));
        let d = '';
        for (let s = 0; s <= steps; s++) {
            const { x, y } = spot((s / steps) * to);
            d += `${s ? 'L' : 'M'}${x.toFixed(2)} ${y.toFixed(2)}`;
        }
        return d;
    }

    // reach is how far the learner got: the current course, or the end of a done path.
    function reach(path: PathCard): number {
        const n = path.courses.length;
        if (n === 0) return 0;
        const i = path.courses.findIndex((c) => c.state === 'current');
        if (n < 2) return i === -1 ? 1 : 0;
        return i === -1 ? 1 : i / (n - 1);
    }

    function marks(path: PathCard) {
        return path.languages.flatMap((key) => (languages[key] ? [{ key, ...languages[key] }] : []));
    }

    function lessonHref(path: PathCard): string {
        return path.next ? `/courses/${path.next.course}/lessons/${path.next.id}` : `/paths/${path.id}`;
    }

    function plural(n: number, word: string): string {
        return `${n} ${word}${n === 1 ? '' : 's'}`;
    }
</script>

<AppLayout width="max-w-[1072px]">
    <div class="flex flex-col gap-7">
        <section class="flex flex-col gap-2">
            <h1 class="text-[32px] leading-[1.15] font-semibold tracking-[-0.02em]">Career paths</h1>
            <p class="text-[15px] text-muted-foreground">
                Pick a job and follow its trail. A finished course counts in every path.
            </p>
        </section>

        {#if paths.length === 0}
            <div class="flex flex-col items-center gap-2 rounded-xl bg-card px-6 py-12 text-center shadow-sm">
                <LanternMascot width={40} />
                <p class="text-sm font-medium">No career paths yet</p>
                <p class="text-sm text-muted-foreground">Add paths to the course catalog to see them here.</p>
            </div>
        {:else}
            <ul class="grid grid-cols-[repeat(auto-fill,minmax(min(420px,100%),1fr))] gap-5">
                {#each paths as path, i (path.id)}
                    {@const band = pathBand(path.id, i)}
                    {@const count = path.courses.length}
                    {@const current = path.courses.find((c) => c.state === 'current')}
                    {@const done = count > 0 && !current}
                    {@const goal = stop(count - 1, count)}
                    {@const here = current ? stop(path.courses.indexOf(current), count) : done ? goal : null}
                    {@const to = reach(path)}
                    <li
                        class="group relative flex flex-col overflow-hidden rounded-xl bg-card shadow-sm outline-offset-2 outline-ring has-[.card-link:focus-visible]:outline-2 transition-[box-shadow,translate,scale] duration-200 ease-[cubic-bezier(.23,1,.32,1)] has-[a:active]:scale-[.99] hover:-translate-y-0.5 hover:shadow-[var(--shadow-toast)] motion-reduce:transition-[box-shadow] motion-reduce:hover:translate-y-0 motion-reduce:has-[a:active]:scale-100"
                    >
                        <div
                            aria-hidden="true"
                            class="flex min-h-[148px] flex-col gap-3 px-5 pt-5 pb-4 sm:px-6"
                            style:background={band.bg}
                        >
                            <div class="flex items-center gap-3 sm:gap-5">
                                <PathCharacter
                                    role={pathRole(path.id)}
                                    accent={band.line}
                                    mood={done ? 'happy' : 'calm'}
                                    class="w-[76px] sm:w-28"
                                />
                                <div class="track relative mt-6 h-[58px] min-w-0 flex-1" style:--n={Math.max(count, 1)}>
                                    <svg
                                        class="absolute inset-0 size-full overflow-visible"
                                        viewBox="0 0 100 100"
                                        preserveAspectRatio="none"
                                    >
                                        <path
                                            d={trail(1)}
                                            fill="none"
                                            stroke={band.line}
                                            stroke-opacity=".3"
                                            stroke-width="2"
                                            stroke-linecap="round"
                                            vector-effect="non-scaling-stroke"
                                        />
                                        {#if to > 0}
                                            <path
                                                d={trail(to)}
                                                fill="none"
                                                stroke={flame}
                                                stroke-width="3"
                                                stroke-linecap="round"
                                                vector-effect="non-scaling-stroke"
                                            />
                                        {/if}
                                    </svg>
                                    {#each path.courses as course, c (course.slug)}
                                        {@const at = stop(c, count)}
                                        {@const project = course.slug.startsWith('build-')}
                                        {#if course.state !== 'current'}
                                            <span
                                                class={cn('dot', project ? 'rotate-45 rounded-[2px]' : 'rounded-full')}
                                                style:left={`${at.x}%`}
                                                style:top={`${at.y}%`}
                                                style:background={course.state === 'done' ? flame : band.bg}
                                                style:box-shadow={course.state === 'done'
                                                    ? 'none'
                                                    : course.state === 'started'
                                                      ? `inset 0 0 0 2px ${flame}`
                                                      : `inset 0 0 0 2px ${band.line}80`}
                                            ></span>
                                        {/if}
                                    {/each}
                                    {#if !done}
                                        <span
                                            class="absolute -translate-x-1/2 -translate-y-[130%]"
                                            style:left={`${goal.x}%`}
                                            style:top={`${goal.y}%`}
                                            style:color={band.line}
                                        >
                                            <Flag class="size-3.5" strokeWidth={2.25} />
                                        </span>
                                    {/if}
                                    {#if here}
                                        <span
                                            class="here rounded-full"
                                            style:left={`${here.x}%`}
                                            style:top={`${here.y}%`}
                                            style:background="#FFF6E5"
                                            style:box-shadow={`0 0 0 3px ${flame}, 0 0 14px 2px ${flame}99`}
                                        ></span>
                                        <span class="lamp" style:left={`${here.x}%`} style:top={`${here.y}%`}>
                                            <LanternMascot width={22} mood={done ? 'happy' : 'calm'} />
                                        </span>
                                    {/if}
                                </div>
                            </div>
                            {#if marks(path).length}
                                <ul class="mt-auto flex flex-wrap gap-1.5">
                                    {#each marks(path) as mark (mark.key)}
                                        <li
                                            class="inline-flex h-6 items-center gap-1.5 rounded-full bg-white/[.07] px-2 text-[11px] font-medium"
                                            style:color={band.line}
                                        >
                                            <svg viewBox="0 0 24 24" class="size-3 fill-current">
                                                <path d={mark.mark} />
                                            </svg>
                                            {mark.name}
                                        </li>
                                    {/each}
                                </ul>
                            {/if}
                        </div>

                        <div class="flex flex-1 flex-col gap-1 px-6 pt-5 pb-5">
                            <h2 class="text-lg leading-[1.3] font-semibold">
                                <Link
                                    href={`/paths/${path.id}`}
                                    class="card-link outline-none after:absolute after:inset-0"
                                >
                                    {path.title}
                                </Link>
                            </h2>
                            <p class="text-sm text-muted-foreground tabular-nums">
                                {#if path.doneLessons > 0 && !done}
                                    {path.doneCourses} of {plural(count, 'course')} done · {path.percent}%
                                {:else}
                                    {plural(count, 'course')}
                                {/if}
                            </p>
                            <div class="mt-auto flex items-center gap-3 pt-4">
                                <p class="min-w-0 flex-1 text-sm">
                                    {#if current}
                                        <span class="block text-[13px] text-muted-foreground sm:text-xs">
                                            {path.doneLessons > 0 ? 'Up next' : 'Start with'}
                                        </span>
                                        <span class="block truncate font-medium" title={current.title}>
                                            {current.title}
                                        </span>
                                    {:else if done}
                                        <span class="inline-flex items-center gap-1.5 font-medium text-success">
                                            <Check class="size-4" strokeWidth={2.5} aria-hidden="true" />
                                            Path done
                                        </span>
                                    {/if}
                                </p>
                                {#if current}
                                    <Link
                                        href={lessonHref(path)}
                                        class={cn(
                                            buttonVariants({ variant: path.recent ? 'default' : 'outline' }),
                                            'relative z-10 pr-3.5 max-sm:h-11',
                                        )}
                                    >
                                        {path.doneLessons > 0 ? 'Continue' : 'Start'}
                                        <span class="sr-only">{path.title}</span>
                                        <ArrowRight
                                            class="transition-transform duration-200 ease-[cubic-bezier(.23,1,.32,1)] group-hover:translate-x-0.5 motion-reduce:transition-none motion-reduce:group-hover:translate-x-0"
                                            aria-hidden="true"
                                        />
                                    </Link>
                                {/if}
                            </div>
                        </div>
                    </li>
                {/each}
            </ul>
        {/if}

        {#if shared.length}
            <section
                aria-labelledby="shared-title"
                class="flex flex-col gap-3.5 rounded-xl bg-card px-6 py-5 shadow-sm"
            >
                <div class="flex items-baseline gap-3">
                    <h2 id="shared-title" class="flex-1 text-base font-semibold">In every path</h2>
                    <span class="text-[13px] text-muted-foreground tabular-nums">
                        {sharedDone} of {shared.length} done
                    </span>
                </div>
                <ul class="flex flex-wrap gap-2">
                    {#each shared as course (course.slug)}
                        {@const mark = languages[course.language]}
                        <li>
                            <Link
                                href={`/courses/${course.slug}`}
                                class={cn(
                                    'inline-flex h-8 items-center max-sm:h-10 gap-1.5 rounded-full px-3 text-xs font-medium transition-[background-color,scale] duration-150 active:scale-[.97] motion-reduce:active:scale-100',
                                    course.state === 'done'
                                        ? 'bg-success-bg text-foreground hover:bg-[color-mix(in_oklch,var(--success-bg),var(--foreground)_6%)]'
                                        : 'bg-muted hover:bg-[color-mix(in_oklch,var(--muted),var(--foreground)_6%)]',
                                    course.state === 'todo' ? 'text-muted-foreground' : 'text-foreground',
                                )}
                            >
                                {#if course.state === 'done'}
                                    <Check class="size-3.5 text-success" strokeWidth={2.5} aria-hidden="true" />
                                    <span class="sr-only">Done:</span>
                                {:else if course.state === 'started'}
                                    <svg width="14" height="14" viewBox="0 0 20 20" aria-hidden="true">
                                        <circle
                                            cx="10"
                                            cy="10"
                                            r="8"
                                            fill="none"
                                            class="stroke-border"
                                            stroke-width="3"
                                        />
                                        <circle
                                            cx="10"
                                            cy="10"
                                            r="8"
                                            fill="none"
                                            class="stroke-ring"
                                            stroke-width="3"
                                            pathLength="100"
                                            stroke-dasharray={`${course.percent} 100`}
                                            transform="rotate(-90 10 10)"
                                        />
                                    </svg>
                                    <span class="sr-only">{course.percent}% done:</span>
                                {:else if mark}
                                    <svg viewBox="0 0 24 24" class="size-3 fill-current" aria-hidden="true">
                                        <path d={mark.mark} />
                                    </svg>
                                {/if}
                                {course.title}
                            </Link>
                        </li>
                    {/each}
                </ul>
            </section>
        {/if}
    </div>
</AppLayout>

<style>
    .track {
        container-type: inline-size;
        --dot: clamp(6px, calc(60cqw / var(--n)), 11px);
    }

    .dot,
    .here,
    .lamp {
        position: absolute;
        translate: -50% -50%;
    }

    .dot {
        width: var(--dot);
        height: var(--dot);
    }

    .here {
        width: calc(var(--dot) + 3px);
        height: calc(var(--dot) + 3px);
    }

    /* The lantern stands on the current stop and hops a little when the card is hovered. */
    .lamp {
        translate: -50% calc(-100% - 7px);
        transition: transform 200ms cubic-bezier(0.23, 1, 0.32, 1);
    }

    @media (hover: hover) {
        :global(.group:hover) .lamp {
            transform: translateY(-3px);
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .lamp {
            transition: none;
        }

        :global(.group:hover) .lamp {
            transform: none;
        }
    }
</style>
