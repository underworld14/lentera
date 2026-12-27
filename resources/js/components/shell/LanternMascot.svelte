<script lang="ts">
    import LanternBody from './LanternBody.svelte';

    // calm: the course map. happy: a correct answer. sad: a wrong answer.
    let { width = 52, mood = 'calm' }: { width?: number; mood?: 'calm' | 'happy' | 'sad' } = $props();
</script>

<svg {width} height={(width * 72) / 64} viewBox="0 0 64 72" aria-hidden="true" class="flex-none overflow-visible">
    <LanternBody {mood} />
</svg>
