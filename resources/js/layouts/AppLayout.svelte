<script lang="ts">
    import { Link, page, router } from '@inertiajs/svelte';
    import { House, KeyRound, LogOut, Menu, Route, Search, Settings, Target, Users, X } from '@lucide/svelte';
    import { ModeWatcher } from 'mode-watcher';
    import type { Component, Snippet } from 'svelte';

    import CompletionToast from '@/components/progress/CompletionToast.svelte';
    import DailyGoal from '@/components/progress/DailyGoal.svelte';
    import SearchDialog from '@/components/search/SearchDialog.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import ThemeToggle from '@/components/shell/ThemeToggle.svelte';
    import * as DropdownMenu from '@/components/ui/dropdown-menu';
    import { Toaster } from '@/components/ui/sonner';
    import { useFlashToast } from '@/lib/flash-toast.svelte';
    import { cn } from '@/lib/utils';
    import type { Completion } from '@/types/progress';
    import type { SharedProps } from '@/types/shared';

    let {
        children,
        header,
        width = 'max-w-6xl',
        bleed = false,
        panel,
        panelOpen = false,
        completion = null,
    }: {
        children: Snippet;
        header?: Snippet<[{ openSearch: () => void }]>;
        width?: string;
        // A bleed page, such as the challenge page, fills the screen under the
        // header and sets its own space.
        bleed?: boolean;
        // A side panel, such as the tutor. It is on the right of the page on
        // a wide screen and over the page on a phone. A closed panel stays in
        // the page, so it keeps its state.
        panel?: Snippet;
        panelOpen?: boolean;
        // A completion that the page finds and shows itself, such as a
        // passed challenge. It replaces the server's completion flash, and
        // only the daily goal toast shows for it.
        completion?: Completion | null;
    } = $props();

    type NavItem = { label: string; href: string; icon: Component; active: boolean };

    const shared = $derived(page.props as SharedProps);
    const flashCompletion = $derived((page.flash?.completion as Completion | undefined) ?? null);
    const currentUser = $derived(shared.auth?.user ?? null);
    const navItems = $derived<NavItem[]>([
        { label: 'Home', href: '/dashboard', icon: House, active: page.url.startsWith('/dashboard') },
        // A course page is part of a path.
        {
            label: 'Paths',
            href: '/paths',
            icon: Route,
            active: page.url.startsWith('/paths') || page.url.startsWith('/courses'),
        },
        { label: 'Practice', href: '/practice', icon: Target, active: page.url.startsWith('/practice') },
        ...(currentUser?.is_admin
            ? [
                  {
                      label: 'Students',
                      href: '/admin/students',
                      icon: Users,
                      active: page.url.startsWith('/admin/students'),
                  },
              ]
            : []),
    ]);

    let menuOpen = $state(false);
    let searchOpen = $state(false);
    let menuToggle = $state<HTMLButtonElement | null>(null);
    let menuNav = $state<HTMLElement | null>(null);

    $effect(() => {
        if (menuOpen) menuNav?.querySelector<HTMLElement>('a, button')?.focus();
    });

    function closeMenu() {
        menuOpen = false;
        menuToggle?.focus();
    }

    const searchShortcut =
        typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘K' : 'Ctrl K';

    function onWindowKeydown(event: KeyboardEvent) {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
            event.preventDefault();
            searchOpen = true;
        }
        if (event.key === 'Escape' && menuOpen) closeMenu();
    }

    function openSearch() {
        menuOpen = false;
        searchOpen = true;
    }

    useFlashToast();

    function initials(name: string): string {
        return name
            .trim()
            .split(/\s+/)
            .slice(0, 2)
            .map((part) => part[0]?.toUpperCase() ?? '')
            .join('');
    }

    const ghost =
        'inline-flex h-10 flex-none items-center justify-center gap-2 rounded-lg px-4 text-sm font-medium whitespace-nowrap transition-[background-color,transform] duration-150 hover:bg-muted active:scale-[.97] motion-reduce:active:scale-100';
    const iconButton = cn(ghost, 'w-10 px-0 text-muted-foreground hover:text-foreground');
</script>

<ModeWatcher />
<svelte:window onkeydown={onWindowKeydown} />
<SearchDialog bind:open={searchOpen} />

<div class="flex min-h-screen flex-col bg-background text-foreground">
    {#if header}
        {@render header({ openSearch })}
    {:else}
        <header class="sticky top-0 z-40 flex h-[60px] flex-none items-center gap-3 border-b bg-card px-3 sm:px-6">
            <button
                type="button"
                class={cn(iconButton, 'lg:hidden')}
                aria-label={menuOpen ? 'Close navigation menu' : 'Open navigation menu'}
                aria-expanded={menuOpen}
                aria-controls={menuOpen ? 'app-menu' : undefined}
                bind:this={menuToggle}
                onclick={() => (menuOpen = !menuOpen)}
            >
                {#if menuOpen}<X class="size-5" />{:else}<Menu class="size-5" />{/if}
            </button>
            <Link href="/dashboard" class="flex items-center gap-2 text-base font-semibold tracking-[-0.01em]">
                <LenteraLogo />
                lentera
            </Link>

            <nav aria-label="Main" class="ml-3 hidden gap-1 lg:flex">
                {#each navItems as item (item.label)}
                    <Link
                        href={item.href}
                        class={cn(ghost, item.active && 'bg-muted')}
                        aria-current={item.active ? 'page' : undefined}
                    >
                        <item.icon class="size-4" />
                        {item.label}
                    </Link>
                {/each}
            </nav>

            <div class="flex-1"></div>

            <button
                type="button"
                onclick={openSearch}
                aria-keyshortcuts="Meta+K Control+K"
                class="hidden h-10 w-60 items-center gap-2 rounded-lg bg-control px-4 text-sm text-muted-foreground shadow-xs transition-[background-color,transform] duration-150 hover:bg-muted active:scale-[.97] motion-reduce:active:scale-100 xl:inline-flex"
            >
                <Search class="size-4" />
                <span class="flex-1 text-left">Search</span>
                <kbd class="rounded bg-muted px-1.5 py-px font-mono text-[11px]">{searchShortcut}</kbd>
            </button>
            <button type="button" onclick={openSearch} class={cn(iconButton, 'xl:hidden')} aria-label="Search">
                <Search class="size-4" />
            </button>
            {#if currentUser}
                <Link
                    href="/settings"
                    class={cn(iconButton, 'hidden sm:inline-flex')}
                    aria-label="Settings"
                    title="Settings"
                >
                    <Settings class="size-4" />
                </Link>
            {/if}
            <ThemeToggle class="hidden sm:inline-flex" />

            {#if shared.progress}
                <DailyGoal progress={shared.progress} />
            {/if}

            {#if currentUser}
                <DropdownMenu.Root>
                    <DropdownMenu.Trigger
                        class="ml-1 flex size-8 flex-none items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground transition-transform hover:text-foreground active:scale-[.97] motion-reduce:active:scale-100"
                        aria-label="User menu"
                    >
                        {initials(currentUser.name)}
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Content align="end" sideOffset={8} class="w-60">
                        <div class="px-2 py-1.5">
                            <p class="truncate text-sm font-medium">{currentUser.name}</p>
                            <p class="truncate text-xs text-muted-foreground">{currentUser.email}</p>
                        </div>
                        <DropdownMenu.Separator />
                        <DropdownMenu.Item onSelect={() => router.visit('/settings')}>
                            <Settings class="size-4 text-muted-foreground" />
                            Settings
                        </DropdownMenu.Item>
                        <DropdownMenu.Item onSelect={() => router.visit('/change-password')}>
                            <KeyRound class="size-4 text-muted-foreground" />
                            Change password
                        </DropdownMenu.Item>
                        <DropdownMenu.Separator />
                        <DropdownMenu.Item variant="destructive" onSelect={() => router.post('/logout')}>
                            <LogOut class="size-4" />
                            Sign out
                        </DropdownMenu.Item>
                    </DropdownMenu.Content>
                </DropdownMenu.Root>
            {/if}
        </header>

        {#if menuOpen}
            <div id="app-menu" class="fixed inset-x-0 top-[60px] bottom-0 z-30 bg-black/40 lg:hidden">
                <nav bind:this={menuNav} aria-label="Main" class="flex flex-col gap-1 border-b bg-card p-3 shadow-sm">
                    {#each navItems as item (item.label)}
                        <Link
                            href={item.href}
                            onclick={() => (menuOpen = false)}
                            class={cn(ghost, 'h-11 justify-start', item.active && 'bg-muted')}
                            aria-current={item.active ? 'page' : undefined}
                        >
                            <item.icon class="size-4" />
                            {item.label}
                        </Link>
                    {/each}
                    {#if currentUser}
                        <Link
                            href="/settings"
                            onclick={() => (menuOpen = false)}
                            class={cn(ghost, 'h-11 justify-start')}
                        >
                            <Settings class="size-4" />
                            Settings
                        </Link>
                    {/if}
                    <div class="flex items-center justify-between border-t pt-2 pl-4 text-sm text-muted-foreground">
                        Theme
                        <ThemeToggle />
                    </div>
                    {#if shared.progress}
                        <p class="px-4 pb-1 text-sm text-muted-foreground">
                            Streak: {shared.progress.streak}
                            {shared.progress.streak === 1 ? 'day' : 'days'}
                        </p>
                    {/if}
                </nav>
                <button
                    type="button"
                    class="absolute inset-0 -z-10 size-full cursor-default"
                    aria-label="Close navigation menu"
                    tabindex="-1"
                    onclick={closeMenu}
                ></button>
            </div>
        {/if}
    {/if}

    <CompletionToast
        completion={completion ?? flashCompletion}
        progress={shared.progress ?? null}
        goalOnly={!!completion}
    />

    <div class="flex min-h-0 flex-1">
        {#if bleed}
            <main inert={menuOpen} tabindex="-1" class="flex min-h-0 min-w-0 flex-1 flex-col outline-none">
                {@render children()}
            </main>
        {:else}
            <main inert={menuOpen} tabindex="-1" class="min-w-0 flex-1 px-4 pt-8 pb-16 outline-none sm:px-6 sm:pt-10">
                <div class={cn('mx-auto w-full', width)}>{@render children()}</div>
            </main>
        {/if}
        {#if panel}
            <!-- An open panel is visible at once, so it can get the focus. A closed one hides after the motion. -->
            <div
                inert={!panelOpen}
                class={cn(
                    'fixed inset-x-0 top-14 bottom-0 z-40 overflow-clip duration-200 ease-out motion-reduce:transition-none',
                    'lg:sticky lg:z-0 lg:h-[calc(100dvh-3.5rem)] lg:flex-none lg:self-start',
                    panelOpen ? 'transition-[width] lg:w-[360px]' : 'invisible transition-[width,visibility] lg:w-0',
                )}
            >
                <div
                    class={cn(
                        'flex h-full flex-col transition-transform duration-200 ease-out motion-reduce:transition-none lg:w-[360px] lg:translate-x-0 lg:border-l',
                        !panelOpen && 'max-lg:translate-x-full',
                    )}
                >
                    {@render panel()}
                </div>
            </div>
        {/if}
    </div>
</div>

<Toaster richColors position="bottom-right" />
