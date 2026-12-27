<script lang="ts">
    let { size = 24 }: { size?: number } = $props();
</script>

<svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    aria-hidden="true"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
>
    <path d="M9 2.5h6M12 2.5V5" />
    <rect x="6.5" y="5" width="11" height="14" rx="3.5" />
    <path d="M9 21.5h6" />
    <path d="M12 8.6c1.5 1.6 2 2.8 2 3.8a2 2 0 0 1-4 0c0-1 .5-2.2 2-3.8z" class="fill-primary stroke-primary" />
</svg>
