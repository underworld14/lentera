<script lang="ts">
    let { role, rating = null }: { role: string; rating?: string | null } = $props();
</script>

<span
    class="inline-flex h-7 flex-none items-center gap-2 rounded-full bg-muted px-3 text-[13px] text-muted-foreground"
    data-testid="role"
>
    <span class="size-2 rounded-full bg-primary" aria-hidden="true"></span>
    {role}{#if rating}&nbsp;· {rating}{/if}
</span>
