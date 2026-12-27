<script lang="ts">
    import { onMount } from 'svelte';

    import LanternBody from '@/components/shell/LanternBody.svelte';
    import type { CourseChapter } from '@/types/course';

    // A course as a kampung at night. Each chapter is a house and each lesson is a window. A window
    // lights when its own lesson is done, and the wall and the roof get their color with it.
    // With onpick, each house is a button. Without it, the scene is one picture with label as its name.
    let {
        chapters,
        selected = null,
        onpick,
        label,
        seenKey,
    }: {
        chapters: CourseChapter[];
        selected?: number | null;
        onpick?: (chapter: number) => void;
        label: string;
        // The browser keeps the lit windows of the last visit under this key, so new ones light once.
        seenKey?: string;
    } = $props();

    const walls = ['#e08f6f', '#7fbf9f', '#e8bb58', '#7ab3cc', '#d992a8', '#a9c06d', '#e6ac7c'];
    const bulbs = ['#ffd071', '#ff9d7a', '#bfe8d2'];
    const stars = Array.from({ length: 24 }, (_, k) => ({
        x: ((k * 0.618) % 1) * 100,
        y: ((k * k * 0.137 + 0.05) % 1) * 150 + 6,
        r: k % 5 ? 0.8 : 1.4,
        o: 0.35 + (k % 3) * 0.2,
    }));

    const allDone = $derived(chapters.every((ch) => ch.state === 'done'));
    const houses = $derived(chapters.map(build));

    // Rows of almost equal length, so that no house stands alone in the last row.
    function perRow(most: number): number {
        const rows = Math.max(1, Math.ceil(chapters.length / most));
        return Math.max(1, Math.ceil(chapters.length / rows));
    }

    let fresh = $state<string[]>([]);

    onMount(() => {
        if (!seenKey) return;
        const lit = chapters.flatMap((ch) => ch.lessons.filter((l) => l.state === 'done').map((l) => l.id));
        try {
            const seen = JSON.parse(localStorage.getItem(seenKey) ?? 'null') as string[] | null;
            if (seen) fresh = lit.filter((id) => !seen.includes(id));
            localStorage.setItem(seenKey, JSON.stringify(lit));
        } catch {
            // The light-up is optional. The windows show the correct state without it.
        }
    });

    // The house is drawn in its own box: 10 units for the roof on each side, and the ground at the bottom.
    function build(ch: CourseChapter, i: number) {
        const count = ch.lessons.length;
        const columns = count <= 6 ? 3 : count <= 12 ? 4 : 5;
        const floors = Math.max(1, Math.ceil(count / columns));
        const width = columns * 24 + 16;
        const height = floors * 30 + 34;
        const top = 38;
        const left = 10;
        const right = left + width;
        const middle = left + width / 2;
        const roofs = [
            `M${left - 9} ${top + 2}L${middle} ${top - 32}L${right + 9} ${top + 2}z`,
            `M${left - 10} ${top + 2}L${left + 18} ${top - 26}H${right - 18}L${right + 10} ${top + 2}z`,
            `M${left - 10} ${top + 2}L${left + 15} ${top - 13}L${left + width * 0.3} ${top - 36}H${left + width * 0.7}L${right - 15} ${top - 13}L${right + 10} ${top + 2}z`,
        ];
        return {
            chapter: ch,
            box: { width: width + 20, height: top + height },
            left,
            top,
            width,
            height,
            middle,
            roof: roofs[(ch.number + 2) % 3],
            wall: walls[(ch.number - 1 + walls.length) % walls.length],
            lit: count ? Math.round((ch.done / count) * 100) : 0,
            // The lessons fill the house from the ground up. A short top floor is in the middle.
            windows: ch.lessons.map((lesson, n) => {
                const floor = Math.floor(n / columns);
                const onFloor = Math.min(columns, count - floor * columns);
                return {
                    lesson,
                    x: middle - onFloor * 12 + (n % columns) * 24 + 5,
                    y: top + height - 55 - floor * 30,
                    guest: (n * 7 + i * 3) % 6 === 2 ? (n + i) % 3 : null,
                };
            }),
            bulbs: Array.from({ length: columns * 2 + 1 }, (_, q) => ({
                x: left + 4 + (q * (width - 8)) / (columns * 2),
                y: top + 7 + (q % 2) * 3,
                color: bulbs[q % 3],
            })),
            lantern: ch.state === 'current' || (allDone && i === chapters.length - 1),
        };
    }

    function status(ch: CourseChapter): string {
        const text =
            ch.state === 'done' ? 'done' : ch.done > 0 ? `${ch.done} of ${ch.lessons.length} done` : 'not started';
        return `Chapter ${ch.number}: ${ch.title}, ${text}`;
    }
</script>

{#snippet house(h: ReturnType<typeof build>)}
    <svg
        aria-hidden="true"
        viewBox={`0 0 ${h.box.width} ${h.box.height}`}
        class="house"
        style:--width={h.box.width}
        style:--lit={`${h.lit}%`}
        style:--wall={h.wall}
    >
        <rect class="wall" x={h.left} y={h.top} width={h.width} height={h.height} />
        <path d={`M${h.left + h.width - 9} ${h.top}h9v${h.height}h-9z`} opacity=".16" />
        <path class="roof" d={h.roof} />
        {#each h.windows as w (w.lesson.id)}
            {@const at = fresh.indexOf(w.lesson.id)}
            <g
                class={['window', w.lesson.state, at !== -1 && 'fresh']}
                style:--delay={`${400 + Math.min(at, 8) * 90}ms`}
                transform={`translate(${w.x} ${w.y})`}
            >
                <rect class="pane" width="14" height="19" rx="1.5" />
                {#if w.guest !== null && w.lesson.state === 'done'}
                    <g class="guest">
                        {#if w.guest === 0}
                            <path d="M2 19v-5q0-3 3-4l-.6-3 2 1.4h1.4l2-1.4-.6 3q3 2 2.6 9z" />
                        {:else if w.guest === 1}
                            <path
                                d="M4 19l-.8-5h7.6L10 19zM7 14V8M7 11q-4 0-4-4 4 0 4 4M7 10q4 0 4-5-4 0-4 5"
                                stroke="#6b3c14"
                            />
                        {:else}
                            <circle cx="7" cy="9" r="3" /><path d="M1.5 19q0-7 5.5-7t5.5 7z" />
                        {/if}
                    </g>
                {/if}
            </g>
        {/each}
        <rect x={h.middle - 8} y={h.box.height - 27} width="16" height="27" rx="1.5" fill="#0c2927" />
        <circle cx={h.middle + 4} cy={h.box.height - 13} r="1.3" fill="#f2a324" />
        {#if h.chapter.state === 'done' && h.chapter.lessons.length}
            {#each h.bulbs as bulb (bulb.x)}
                <circle cx={bulb.x} cy={bulb.y} r="2.2" fill={bulb.color} />
            {/each}
        {/if}
        {#if h.lantern}
            <svg
                x={h.box.width - 22}
                y={h.box.height - 47}
                width="44"
                height="49.5"
                viewBox="0 0 64 72"
                class="lantern"
            >
                <LanternBody mood={allDone ? 'happy' : 'calm'} />
            </svg>
        {/if}
    </svg>
    <span aria-hidden="true" class="name"><span>{h.chapter.number}. {h.chapter.title}</span></span>
{/snippet}

<div
    class={['scene', !onpick && 'picture']}
    data-testid="kampung"
    style:--narrow={perRow(3)}
    style:--medium={perRow(5)}
    style:--wide={perRow(9)}
>
    <svg aria-hidden="true" class="sky">
        {#each stars as star (star.x)}
            <circle cx={`${star.x}%`} cy={star.y} r={star.r} fill="#cfe5df" opacity={star.o} />
        {/each}
    </svg>
    {#if onpick}
        <ol class="street" aria-label={label}>
            {#each houses as h (h.chapter.number)}
                <li class="plot">
                    <button
                        type="button"
                        aria-label={status(h.chapter)}
                        aria-pressed={selected === h.chapter.number}
                        onclick={() => onpick(h.chapter.number)}
                    >
                        {@render house(h)}
                    </button>
                </li>
            {/each}
        </ol>
    {:else}
        <div class="street" role="img" aria-label={label}>
            {#each houses as h (h.chapter.number)}
                <div class="plot">{@render house(h)}</div>
            {/each}
        </div>
    {/if}
</div>

<style>
    /* The night colors do not change with the theme, like the bands on the career paths page. */
    .scene {
        --name: 44px;
        position: relative;
        container-type: inline-size;
        overflow: hidden;
        background: #10302f;
        color: #dcebe7;
    }

    .sky {
        position: absolute;
        inset: 0;
        width: 100%;
        height: 100%;
    }

    .street {
        --columns: var(--narrow);
        --unit: min(0.56px, (100cqw - 16px) / var(--columns) / 160);
        position: relative;
        isolation: isolate;
        display: flex;
        flex-wrap: wrap;
        align-items: flex-end;
        justify-content: center;
        row-gap: 14px;
        padding: 22px 8px 6px;
    }

    .plot {
        position: relative;
        display: flex;
        flex: 0 0 calc(100% / var(--columns));
        min-width: 0;
        justify-content: center;
    }

    /* Each house paints the ground of its row. It is behind all the houses, and a later row covers it. */
    .plot::before {
        content: '';
        position: absolute;
        z-index: -1;
        left: -100vw;
        right: -100vw;
        bottom: -100vh;
        height: calc(100vh + var(--name) + 5px);
        border-top: 2px solid #2f6f67;
        background: #1c514c;
    }

    .plot > button,
    .picture .plot {
        display: flex;
        flex-direction: column;
        align-items: center;
        width: 100%;
        max-width: 128px;
    }

    .plot > button {
        border-radius: 8px;
        cursor: pointer;
        outline: none;
        transition: transform 150ms cubic-bezier(0.23, 1, 0.32, 1);
    }

    .plot > button:active {
        transform: scale(0.97);
    }

    .plot > button:focus-visible {
        box-shadow: 0 0 0 2px #ffd071;
    }

    .house {
        width: calc(var(--width) * var(--unit));
        overflow: visible;
    }

    .wall {
        fill: color-mix(in srgb, var(--wall) var(--lit), #17403d);
    }

    .roof {
        fill: color-mix(in srgb, #b5553a var(--lit), #0b2524);
    }

    .pane {
        fill: #0a2221;
    }

    .current .pane {
        stroke: #f2a324;
        stroke-width: 1.8;
    }

    .done .pane {
        fill: #ffd071;
    }

    .guest {
        fill: #6b3c14;
        stroke-width: 1.2;
    }

    .fresh .pane {
        animation: light-up 600ms cubic-bezier(0.23, 1, 0.32, 1) var(--delay) backwards;
    }

    .fresh .guest {
        animation: appear 300ms linear calc(var(--delay) + 300ms) backwards;
    }

    .lantern {
        overflow: visible;
    }

    .name {
        display: block;
        width: 104px;
        max-width: 100%;
        height: var(--name);
        padding-top: 9px;
        text-align: center;
        font-size: 13px;
        line-height: 16px;
    }

    .name > span {
        display: -webkit-box;
        overflow: hidden;
        -webkit-box-orient: vertical;
        -webkit-line-clamp: 2;
        line-clamp: 2;
        width: fit-content;
        margin-inline: auto;
        overflow-wrap: anywhere;
        border-radius: 5px;
        padding: 0 4px;
    }

    .plot > button:hover .name > span {
        color: #fff6e5;
    }

    .plot > button[aria-pressed='true'] .name > span {
        background: #fff6e5;
        color: #10302f;
    }

    @container (min-width: 480px) {
        .street {
            --columns: var(--medium);
            --unit: min(0.8px, (100cqw - 40px) / var(--columns) / 160);
            row-gap: 24px;
            padding: 28px 20px 10px;
        }
    }

    @container (min-width: 800px) {
        .street {
            --columns: var(--wide);
        }

        /* Nine names in a row have less room. */
        .name {
            font-size: 12px;
        }
    }

    /* A picture has few houses, so they are larger and stand near each other. */
    .picture .plot {
        max-width: 170px;
    }

    @container (min-width: 480px) {
        .picture .street {
            --unit: 1px;
        }
    }

    @keyframes light-up {
        from {
            fill: #0a2221;
        }
        40% {
            fill: #fff6e5;
        }
    }

    @keyframes appear {
        from {
            opacity: 0;
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .fresh .pane,
        .fresh .guest {
            animation: none;
        }

        .plot > button {
            transition: none;
        }
    }
</style>
