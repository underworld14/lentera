<script lang="ts">
    import LanternBody from '@/components/shell/LanternBody.svelte';
    import type { PathRole } from '@/lib/pathArt';

    // The lantern dressed for a job. The waving hand moves when a parent .group is hovered.
    let {
        role,
        accent,
        mood = 'calm',
        class: className = '',
    }: { role: PathRole; accent: string; mood?: 'calm' | 'happy'; class?: string } = $props();

    const ink = '#8A4B08';
    const dark = '#2E3440';
</script>

{#snippet arm(d: string, x: number, y: number)}
    <path {d} fill="none" stroke={ink} stroke-width="2.4" stroke-linecap="round" />
    <circle cx={x} cy={y} r="2.3" fill="#FFF6E5" stroke={ink} stroke-width="1.4" />
{/snippet}

{#snippet wave()}
    <g class="wave-r">{@render arm('M75 70q9-1 12-8', 87, 62)}</g>
{/snippet}

<svg viewBox="0 0 120 100" aria-hidden="true" class={['h-auto flex-none overflow-visible', className]}>
    <ellipse cx="60" cy="86" rx="27" ry="3" fill="#000" opacity=".28" />

    {#if role === 'backend'}
        <rect x="88" y="44" width="26" height="41" rx="3" fill="#EDE6DA" stroke="#6B5848" stroke-width="1.5" />
        {#each [48, 60, 72] as y (y)}
            <rect x="91" {y} width="20" height="9" rx="1.5" fill={dark} />
            <circle cx="94.5" cy={y + 4.5} r="1.5" fill={accent} />
            <circle cx="98.5" cy={y + 4.5} r="1.5" fill={y === 60 ? '#5A6372' : '#7BD88F'} />
            <path d={`M102 ${y + 3}h6M102 ${y + 6}h6`} stroke="#5A6372" stroke-width="1" />
        {/each}
        <path d="M40 58C40 22 80 22 80 58" fill="none" stroke={dark} stroke-width="3" />
        {@render arm('M75 66q8 2 12-1', 87, 65)}
        <g class="wave-l">{@render arm('M45 70q-9-1-12-8', 33, 62)}</g>
    {:else if role === 'api'}
        <rect x="4" y="58" width="30" height="21" rx="2" fill={dark} stroke="#6B5848" stroke-width="1.5" />
        <path
            d="M13 64.5l-4 4 4 4M25 64.5l4 4-4 4M21 63l-4 11"
            fill="none"
            stroke={accent}
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
        />
        <path d="M1 79h36l-2.5 5h-31z" fill="#CFC6B8" stroke="#6B5848" stroke-width="1.2" stroke-linejoin="round" />
        {@render arm('M45 70q-5 5-8 10', 37, 80)}
        {@render wave()}
    {:else if role === 'devops'}
        <rect x="84" y="69" width="34" height="16" rx="1.5" fill="#2F7FB8" />
        <path d="M89 71.5v11M94 71.5v11M99 71.5v11M104 71.5v11M109 71.5v11M114 71.5v11" stroke="#1F5F8B" />
        <rect x="89" y="53" width="26" height="16" rx="1.5" fill="#D9534F" />
        <path d="M94 55.5v11M99 55.5v11M104 55.5v11M109 55.5v11" stroke="#A93A37" />
        {@render arm('M75 67q6 0 10 3', 85, 70)}
        <path d="M31 63L23 55" stroke="#9AA3AE" stroke-width="3.2" stroke-linecap="round" />
        <path
            d="M24.5 50.5a5.5 5.5 0 1 0-3.6 7"
            fill="none"
            stroke="#9AA3AE"
            stroke-width="3.2"
            stroke-linecap="round"
        />
        <g class="wave-l">{@render arm('M45 70q-8 0-12-6', 32, 64)}</g>
    {:else if role === 'data'}
        <path d="M12 70L7 85M28 70l5 15M20 70v15" stroke="#8C7663" stroke-width="2" stroke-linecap="round" />
        <rect x="3" y="42" width="34" height="28" rx="2.5" fill="#FFFDF7" stroke="#6B5848" stroke-width="1.5" />
        <rect x="8" y="58" width="5" height="8" rx="1" fill="#7C5CC4" />
        <rect x="16" y="53" width="5" height="13" rx="1" fill="#7C5CC4" />
        <rect x="24" y="48" width="5" height="18" rx="1" fill="#7C5CC4" />
        <path
            d="M7 55l7-6 7 2 10-7M27.5 43.5L31 44l-.5 3.5"
            fill="none"
            stroke="#F2A324"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
        />
        {@render arm('M45 67q-5-3-7-10', 38, 57)}
        {@render wave()}
    {/if}

    <g transform="translate(28 22)">
        <LanternBody {mood} />
    </g>

    {#if role === 'backend'}
        <rect x="37" y="54" width="7" height="12" rx="3.5" fill={dark} />
        <rect x="76" y="54" width="7" height="12" rx="3.5" fill={dark} />
        <path d="M40.5 65q1 6 10.5 4.5" fill="none" stroke={dark} stroke-width="2" stroke-linecap="round" />
        <circle cx="52" cy="69.3" r="2" fill={accent} />
    {:else if role === 'api'}
        <path d="M44 41C44 24 76 24 76 41z" fill="#3178C6" />
        <rect x="42" y="37" width="36" height="7" rx="3.5" fill="#5A95DA" />
        <path d="M48 38.5v4M54 38.5v4M60 38.5v4M66 38.5v4M72 38.5v4" stroke="#3178C6" stroke-linecap="round" />
        <circle cx="60" cy="24.5" r="4" fill="#EAF2FB" />
    {:else if role === 'devops'}
        <path d="M45 40C45 22 75 22 75 40z" fill="#F07A2E" />
        <rect x="40" y="37.5" width="40" height="4.5" rx="2.25" fill="#F07A2E" />
        <path d="M60 26v11" stroke="#C85A16" stroke-width="2.4" stroke-linecap="round" />
        <path d="M50 34q2-6 7-7.5" fill="none" stroke="#FFB27A" stroke-width="1.6" stroke-linecap="round" />
    {:else if role === 'data'}
        <g fill="#FFFFFF" fill-opacity=".25" stroke="#2A1E14" stroke-width="1.3">
            <circle cx="56" cy="62" r="3.7" />
            <circle cx="64.4" cy="62" r="3.7" />
        </g>
        <path d="M59.7 61.6h1M52.3 61.6h-3M68.1 61.6h3" stroke="#2A1E14" stroke-width="1.3" stroke-linecap="round" />
    {/if}
</svg>

<style>
    .wave-r,
    .wave-l {
        transform-box: view-box;
        transition: rotate 300ms cubic-bezier(0.23, 1, 0.32, 1);
    }

    .wave-r {
        transform-origin: 75px 70px;
    }

    .wave-l {
        transform-origin: 45px 70px;
    }

    @media (hover: hover) {
        :global(.group:hover) .wave-r {
            rotate: -14deg;
        }

        :global(.group:hover) .wave-l {
            rotate: 10deg;
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .wave-r,
        .wave-l {
            transition: none;
        }

        :global(.group:hover) .wave-r,
        :global(.group:hover) .wave-l {
            rotate: none;
        }
    }
</style>
