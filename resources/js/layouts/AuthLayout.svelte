<script lang="ts">
    import { Link, page } from '@inertiajs/svelte';
    import { ModeWatcher } from 'mode-watcher';
    import type { Snippet } from 'svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import { Toaster } from '@/components/ui/sonner';
    import { useFlashToast } from '@/lib/flash-toast.svelte';
    import type { SharedProps } from '@/types/shared';

    let {
        heading,
        description,
        children,
        footer,
    }: {
        heading: string;
        description: string;
        children: Snippet;
        footer?: Snippet;
    } = $props();

    const shared = $derived(page.props as SharedProps);
    const appName = $derived(shared.name || 'Lentera');
    const flashStatus = $derived(
        typeof page.flash?.status === 'string'
            ? page.flash.status
            : typeof shared.status === 'string'
              ? shared.status
              : null,
    );

    useFlashToast();
</script>

<ModeWatcher />

<div class="grid min-h-dvh bg-background text-foreground lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
    <!-- The lamp panel stays dark in both themes, so the flame reads as light. -->
    <aside
        class="relative hidden overflow-hidden bg-[#1c1917] p-10 text-[#f4f2ef] lg:flex lg:flex-col"
        aria-label={appName}
    >
        <div
            class="pointer-events-none absolute top-1/2 left-1/2 size-[560px] -translate-x-1/2 -translate-y-1/2 rounded-full bg-[radial-gradient(circle,rgb(242_163_36/0.22),transparent_62%)]"
        ></div>
        <Link href="/" class="relative inline-flex items-center gap-2.5 self-start text-lg font-semibold">
            <span class="text-[#f4f2ef]"><LenteraLogo size={26} /></span>
            lentera
        </Link>
        <div class="relative flex flex-1 flex-col items-center justify-center gap-8 text-center">
            <div class="auth-float"><LanternMascot width={148} /></div>
            <p class="max-w-[17rem] text-[22px] leading-snug font-semibold tracking-[-0.01em] text-balance">
                Learn to code, one small step at a time.
            </p>
        </div>
    </aside>

    <main class="flex flex-col items-center justify-center px-5 py-10 sm:px-10">
        <div class="w-full max-w-[380px]">
            <Link href="/" class="mb-8 inline-flex items-center gap-3 lg:hidden" aria-label={appName}>
                <LanternMascot width={44} />
                <span class="text-lg font-semibold">lentera</span>
            </Link>

            <h1 class="text-2xl font-semibold tracking-[-0.02em]">{heading}</h1>
            <p class="mt-1.5 text-sm text-muted-foreground">{description}</p>

            {#if flashStatus}
                <div role="status" class="mt-6 rounded-lg bg-success-bg px-3.5 py-2.5 text-sm font-medium text-success">
                    {flashStatus}
                </div>
            {/if}

            <div class="mt-8">{@render children()}</div>

            {#if footer}
                <div class="mt-8 text-sm text-muted-foreground">{@render footer()}</div>
            {/if}
        </div>
    </main>
</div>

<Toaster richColors position="bottom-right" />

<style>
    .auth-float {
        animation: auth-float 5s cubic-bezier(0.45, 0, 0.55, 1) infinite;
    }
    @keyframes auth-float {
        0%,
        100% {
            transform: translateY(0);
        }
        50% {
            transform: translateY(-8px);
        }
    }
    @media (prefers-reduced-motion: reduce) {
        .auth-float {
            animation: none;
        }
    }
</style>
