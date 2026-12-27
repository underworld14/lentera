<script lang="ts">
    // A lamp that gets dim while the student forgets. Without a strength, it has no light.
    let { strength }: { strength: number | null } = $props();

    // FSRS asks for a review near 90%, so most lamps are between 80% and 100%. The square makes that
    // part of the range easy to see. A lamp with a card always has some light.
    const light = $derived(strength === null ? 0 : Math.max(0.12, Math.max(0, (strength - 0.5) * 2) ** 2));
</script>

<svg aria-hidden="true" width="44" height="52" viewBox="0 0 44 52" class="flex-none" data-testid="memory-lamp">
    <rect width="44" height="52" rx="8" fill="#10302f" />
    <path d="M22 0v10" stroke="#6f9891" stroke-width="1.5" />
    <circle cx="22" cy="28" r="19" fill="#ffd071" opacity={light * 0.24} />
    <path d="M18 9h8v9h-8z" fill="#6b5848" />
    <circle cx="22" cy="28" r="11" fill="#17403d" stroke="#6f9891" stroke-width="1.2" />
    <circle cx="22" cy="28" r="11" fill="#ffd071" opacity={light} />
</svg>
