<svelte:options namespace="svg" />

<script lang="ts">
    // The lantern drawn in a 64×72 box, so that other drawings can put it inside their own <svg>.
    // calm: the course map. happy: a correct answer. sad: a wrong answer.
    let { mood = 'calm' }: { mood?: 'calm' | 'happy' | 'sad' } = $props();
    const uid = $props.id();
</script>

<defs>
    <radialGradient id={`lt-g-${uid}`}>
        <stop offset="0" stop-color="#F2A324" stop-opacity=".45" />
        <stop offset="1" stop-color="#F2A324" stop-opacity="0" />
    </radialGradient>
</defs>
{#if mood !== 'sad'}
    <circle class="lt-glow" cx="32" cy="38" r="34" fill={`url(#lt-g-${uid})`} />
{/if}
<path d="M24 11a8 8 0 0 1 16 0" fill="none" stroke="#6B5848" stroke-width="2.4" stroke-linecap="round" />
<rect x="18" y="10" width="28" height="7" rx="3.5" fill="#6B5848" />
<rect x="13" y="16" width="38" height="41" rx="15" fill="#FFF6E5" stroke="#8A4B08" stroke-width="2" />
<ellipse class="lt-halo" cx="32" cy="40" rx="15" ry="14" fill="#F2A324" opacity=".22" />
<g class={mood === 'sad' ? 'lt-flame lt-low' : 'lt-flame'}>
    {#if mood === 'sad'}
        <path d="M32 27c5 5 9 9 9 15a9 9 0 0 1-18 0c0-6 4-10 9-15z" fill="#F2A324" />
    {:else}
        <path d="M32 22c6 7 11 12 11 19a11 11 0 0 1-22 0c0-7 5-12 11-19z" fill="#F2A324" />
    {/if}
    <path class="lt-core" d="M32 30c3 3.5 5 6 5 9.5a5 5 0 0 1-10 0c0-3.5 2-6 5-9.5z" fill="#FFD27A" opacity=".8" />
    {#if mood === 'happy'}
        <path
            d="M26.3 40.5q1.7-2.4 3.4 0M34.3 40.5q1.7-2.4 3.4 0"
            fill="none"
            stroke="#2A1E14"
            stroke-width="1.7"
            stroke-linecap="round"
        />
        <path d="M28.5 44.2q3.5 4 7 0z" fill="#2A1E14" />
    {:else if mood === 'sad'}
        <ellipse cx="28" cy="41" rx="1.6" ry="2" fill="#2A1E14" />
        <ellipse cx="36" cy="41" rx="1.6" ry="2" fill="#2A1E14" />
        <path d="M29.5 46.5q2.5-2 5 0" fill="none" stroke="#2A1E14" stroke-width="1.6" stroke-linecap="round" />
    {:else}
        <ellipse cx="28" cy="40" rx="1.7" ry="2.3" fill="#2A1E14" />
        <ellipse cx="36" cy="40" rx="1.7" ry="2.3" fill="#2A1E14" />
        <path d="M29.5 45q2.5 2 5 0" fill="none" stroke="#2A1E14" stroke-width="1.6" stroke-linecap="round" />
    {/if}
    {#if mood !== 'sad'}
        <circle cx="25" cy="44" r="1.8" fill="#F28C6B" opacity=".55" />
        <circle cx="39" cy="44" r="1.8" fill="#F28C6B" opacity=".55" />
    {/if}
</g>
<rect x="19" y="56" width="26" height="7" rx="3.5" fill="#6B5848" />
{#if mood === 'happy'}
    <path
        d="M6 20l3 2M4 32h4M58 20l-3 2M60 32h-4M10 9l2 3M54 9l-2 3"
        stroke="#E8950E"
        stroke-width="2"
        stroke-linecap="round"
    />
{/if}

<style>
    .lt-flame {
        transform-box: fill-box;
        transform-origin: 50% 100%;
        animation: lt-flick 2.8s cubic-bezier(0.45, 0, 0.55, 1) infinite;
    }
    .lt-low {
        animation-duration: 4.2s;
    }
    .lt-core {
        animation: lt-core 1.4s cubic-bezier(0.45, 0, 0.55, 1) infinite;
    }
    .lt-halo {
        animation: lt-halo 2.8s cubic-bezier(0.45, 0, 0.55, 1) infinite;
    }
    .lt-glow {
        transform-box: fill-box;
        transform-origin: center;
        animation: lt-glow 2.8s cubic-bezier(0.45, 0, 0.55, 1) infinite;
    }
    @keyframes lt-flick {
        0%,
        100% {
            transform: scale(1, 1) skewX(0);
        }
        25% {
            transform: scale(0.97, 1.04) skewX(-2.5deg);
        }
        50% {
            transform: scale(1.02, 0.98) skewX(1deg);
        }
        75% {
            transform: scale(0.98, 1.03) skewX(2.5deg);
        }
    }
    @keyframes lt-core {
        0%,
        100% {
            opacity: 0.85;
        }
        50% {
            opacity: 0.5;
        }
    }
    @keyframes lt-halo {
        0%,
        100% {
            opacity: 0.18;
        }
        50% {
            opacity: 0.34;
        }
    }
    @keyframes lt-glow {
        0%,
        100% {
            opacity: 0.6;
            transform: scale(0.94);
        }
        50% {
            opacity: 1;
            transform: scale(1.06);
        }
    }
    @media (prefers-reduced-motion: reduce) {
        .lt-flame,
        .lt-core,
        .lt-halo,
        .lt-glow {
            animation: none;
        }
    }
</style>
