<script lang="ts">
    import type { WeekDay } from '@/types/progress';

    // The last seven study days as lamps on a wire. A lamp is lit when the day counts for the streak.
    let { week }: { week: WeekDay[] } = $props();

    // The server gives the dates in Asia/Jakarta, so the browser must not move them to its own time zone.
    function weekday(date: string, style: 'short' | 'long'): string {
        return new Date(`${date}T00:00:00Z`).toLocaleDateString('en-US', { weekday: style, timeZone: 'UTC' });
    }

    // The lamps hang from a wire that is lowest in the middle.
    function drop(i: number): number {
        const x = (i - (week.length - 1) / 2) / (week.length / 2);
        return 8 + (1 - x * x) * 7;
    }
</script>

<div class="week" data-testid="week-lamps">
    <svg aria-hidden="true" class="wire" viewBox="0 0 100 24" preserveAspectRatio="none">
        <path d="M0 8Q50 22 100 8" fill="none" stroke="#6f9891" stroke-width="1" vector-effect="non-scaling-stroke" />
    </svg>
    <ol>
        {#each week as day, i (day.date)}
            {@const today = i === week.length - 1}
            <li>
                <svg
                    aria-hidden="true"
                    width="26"
                    height="32"
                    viewBox="0 0 26 32"
                    class={['lamp', day.studied && 'lit', today && 'today']}
                    style:margin-top={`${drop(i)}px`}
                >
                    <circle class="glow" cx="13" cy="17" r="13" />
                    <path d="M10 1h6v7h-6z" fill="#6b5848" />
                    <circle class="bulb" cx="13" cy="17" r="8" />
                </svg>
                <span aria-hidden="true" class="day">{today ? 'Today' : weekday(day.date, 'short')}</span>
                <span class="sr-only">
                    {today ? 'Today' : weekday(day.date, 'long')}: {day.studied ? 'studied' : 'not studied'}
                </span>
            </li>
        {/each}
    </ol>
</div>

<style>
    /* The night colors of the kampung. They do not change with the theme. */
    .week {
        position: relative;
        border-radius: 8px;
        padding: 0 6px 8px;
        background: #10302f;
        color: #dcebe7;
    }

    .wire {
        position: absolute;
        inset: 0 0 auto;
        width: 100%;
        height: 24px;
    }

    ol {
        position: relative;
        display: grid;
        grid-template-columns: repeat(7, 1fr);
    }

    li {
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: space-between;
        gap: 4px;
    }

    .bulb {
        fill: #17403d;
        stroke: #6f9891;
        stroke-width: 1.2;
    }

    .glow {
        fill: #ffd071;
        opacity: 0;
    }

    .today .bulb {
        stroke: #f2a324;
        stroke-width: 1.8;
    }

    .lit .bulb {
        fill: #ffd071;
        stroke: #ffd071;
    }

    .lit .glow {
        opacity: 0.22;
    }

    .day {
        font-size: 12px;
        line-height: 16px;
    }
</style>
