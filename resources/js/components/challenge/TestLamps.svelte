<script lang="ts">
    import LanternMascot from '@/components/shell/LanternMascot.svelte';

    // A street at night with one lamp for each test. The lantern walks to the first failed test, or to
    // the end when all pass. The result comes from the server in one piece: CSS transitions replay it in
    // one second, and only when the page saw the run wait. The result text and list say the same in words.
    export type Lamp = 'off' | 'passed' | 'failed';

    let { lamps, result }: { lamps: Lamp[]; result: 'waiting' | 'passed' | 'failed' } = $props();

    const walk = 800;
    const start = 9;
    const end = 92;

    // Positions are percent of the width.
    const spots = $derived(lamps.map((_, i) => 20 + ((i + 0.5) * 62) / lamps.length));
    const stop = $derived.by(() => {
        if (result === 'waiting') return start;
        if (result === 'passed') return end;
        const failed = lamps.indexOf('failed');
        return failed === -1 ? start : spots[failed];
    });

    // A lamp changes when the lantern is under it. The lamps after the stop change when it arrives.
    function delay(spot: number): number {
        if (stop === start) return 0;
        return Math.min(1, (spot - start) / (stop - start)) * walk;
    }
</script>

<div
    aria-hidden="true"
    class="street"
    data-testid="test-lamps"
    style:--lamps={lamps.length}
    style:--walk={result === 'waiting' ? '0ms' : `${walk}ms`}
    style:--arrive={stop === start ? '0ms' : `${walk}ms`}
>
    {#each lamps as lamp, i (i)}
        <svg
            viewBox="0 0 56 88"
            preserveAspectRatio="none"
            class={['lamp', lamp]}
            style:left={`${spots[i]}%`}
            style:--delay={`${delay(spots[i])}ms`}
        >
            <path class="beam" d="M21 25L4 77H52L35 25z" />
            <path d="M28 24V77" stroke="#080d18" stroke-width="3.5" />
            <path d="M19 10h18" stroke="#080d18" stroke-width="3.5" stroke-linecap="round" />
            <path class="glass" d="M18 26l3-14h14l3 14z" />
            <path class="cross" d="M25 16.5l6 6M31 16.5l-6 6" />
        </svg>
    {/each}
    <span class="walker" style:left={`${stop}%`}>
        <span class="face before" class:gone={result !== 'waiting'}><LanternMascot width={34} /></span>
        <span class="face after" class:gone={result === 'waiting'}>
            <LanternMascot width={34} mood={result === 'passed' ? 'happy' : 'sad'} />
        </span>
    </span>
</div>

<style>
    /* The night colors do not change with the theme, like the bands on the career paths page. */
    .street {
        position: relative;
        container-type: inline-size;
        height: 88px;
        overflow: hidden;
        background: linear-gradient(#172338 77px, #22324f 77px);
    }

    /* A practice problem can have dozens of tests. The lamps get narrow, so they do not overlap. */
    .lamp {
        position: absolute;
        top: 0;
        width: min(56px, 140cqw / var(--lamps));
        height: 88px;
        translate: -50% 0;
    }

    .glass {
        fill: #3d4f70;
        transition: fill 150ms linear var(--delay);
    }

    .beam {
        fill: #ffd071;
        opacity: 0;
        transition: opacity 150ms linear var(--delay);
    }

    .cross {
        fill: none;
        stroke: #2a0f0c;
        stroke-width: 2.4;
        stroke-linecap: round;
        opacity: 0;
        transition: opacity 150ms linear var(--delay);
    }

    .passed .glass {
        fill: #ffd071;
    }

    .passed .beam {
        opacity: 0.2;
    }

    .failed .glass {
        fill: #f08a7b;
    }

    .failed .cross {
        opacity: 1;
    }

    .walker {
        position: absolute;
        bottom: 7px;
        width: 34px;
        height: 38px;
        translate: -50% 0;
        transition: left var(--walk) linear;
    }

    /* The face changes when the lantern arrives. */
    .face {
        position: absolute;
        inset: 0;
        transition: opacity 0ms linear var(--arrive);
    }

    .gone {
        opacity: 0;
    }

    @media (prefers-reduced-motion: reduce) {
        .walker,
        .face,
        .glass,
        .beam,
        .cross {
            transition: none;
        }
    }
</style>
