<script lang="ts">
    import { Form, page, router } from '@inertiajs/svelte';
    import { Check, Copy, KeyRound, Trash2 } from '@lucide/svelte';

    import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.svelte';
    import { Button } from '@/components/ui/button';
    import { Checkbox } from '@/components/ui/checkbox';
    import { Input } from '@/components/ui/input';
    import { Label } from '@/components/ui/label';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { playCompletionSound, setSoundOn, soundOn } from '@/lib/sound';

    interface CLITokenRow {
        id: number;
        name: string;
        lastUsedAt: string | null;
        createdAt: string;
    }

    interface CLISetup {
        install: string;
        login: string;
    }

    let { cliTokens, cliSetup }: { cliTokens: CLITokenRow[]; cliSetup: CLISetup | null } = $props();

    const setupSteps = $derived(
        cliSetup
            ? [
                  { label: 'Install', command: cliSetup.install },
                  { label: 'Sign in with a token from below', command: cliSetup.login },
              ]
            : [],
    );
    let sound = $state(soundOn());

    function changeSound(on: boolean) {
        setSoundOn(on);
        if (on) playCompletionSound(false);
    }

    let copiedCommand = $state<string | null>(null);
    let commandTimer: ReturnType<typeof setTimeout> | undefined;

    async function copyCommand(command: string) {
        clearTimeout(commandTimer);
        try {
            await navigator.clipboard.writeText(command);
            copiedCommand = command;
        } catch {
            copiedCommand = null;
        }
        commandTimer = setTimeout(() => (copiedCommand = null), 2000);
    }

    const newToken = $derived(page.flash?.cliToken as { name: string; token: string } | undefined);
    const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

    let copyState = $state<'idle' | 'copied' | 'failed'>('idle');
    let copyTimer: ReturnType<typeof setTimeout> | undefined;

    $effect(() => () => {
        clearTimeout(copyTimer);
        clearTimeout(commandTimer);
    });
    let revoking = $state<CLITokenRow | null>(null);
    let processing = $state(false);

    async function copyToken(token: string) {
        clearTimeout(copyTimer);
        try {
            await navigator.clipboard.writeText(token);
            copyState = 'copied';
        } catch {
            copyState = 'failed';
        }
        copyTimer = setTimeout(() => (copyState = 'idle'), 2000);
    }

    function revoke() {
        if (!revoking) return;
        router.delete(`/settings/cli-tokens/${revoking.id}`, {
            preserveScroll: true,
            onStart: () => (processing = true),
            onFinish: () => {
                processing = false;
                revoking = null;
            },
        });
    }
</script>

<AppLayout width="max-w-[712px]">
    <div class="flex flex-col gap-5">
        <h1 class="text-[32px] leading-tight font-semibold tracking-[-0.02em]">Settings</h1>

        <section aria-labelledby="sound" class="rounded-xl bg-card px-6 py-[18px] shadow-sm">
            <h2 id="sound" class="text-base font-semibold">Sound</h2>
            <Label
                for="completion-sound"
                class="mt-3 flex min-h-11 items-center gap-3 border-t pt-3 text-sm font-medium"
            >
                <Checkbox id="completion-sound" bind:checked={sound} onCheckedChange={changeSound} />
                Play a sound for correct answers and completed lessons
            </Label>
        </section>

        {#if setupSteps.length > 0}
            <section aria-labelledby="cli-install" class="rounded-xl bg-card px-6 pt-[18px] pb-6 shadow-sm">
                <h2 id="cli-install" class="text-base font-semibold">Install the CLI</h2>
                <p class="mt-1 mb-4 text-[13px] text-muted-foreground">
                    Run these in a terminal on macOS, Linux or WSL.
                </p>
                <ol class="flex flex-col gap-4 border-t pt-4">
                    {#each setupSteps as step, i (step.command)}
                        <li class="flex flex-col gap-1.5">
                            <p class="text-sm font-medium">{i + 1}. {step.label}</p>
                            <div class="flex items-center gap-2">
                                <code
                                    class="min-w-0 flex-1 rounded-md border bg-background px-3 py-2 font-mono text-sm break-all select-all"
                                >
                                    {step.command}
                                </code>
                                <Button
                                    type="button"
                                    variant="outline"
                                    aria-label={`Copy the ${step.label.toLowerCase()} command`}
                                    onclick={() => copyCommand(step.command)}
                                >
                                    {#if copiedCommand === step.command}<Check class="size-4" />Copied{:else}<Copy
                                            class="size-4"
                                        />Copy{/if}
                                </Button>
                            </div>
                        </li>
                    {/each}
                </ol>
            </section>
        {/if}

        <section aria-labelledby="cli-tokens" class="rounded-xl bg-card px-6 pt-[18px] pb-6 shadow-sm">
            <h2 id="cli-tokens" class="text-base font-semibold">CLI tokens</h2>
            <p class="mt-1 mb-4 text-[13px] text-muted-foreground">
                The lentera CLI uses a token to get the checks of a project lesson and to send the result. Revoke a
                token if you lose the laptop that holds it.
            </p>
            <div class="flex flex-col gap-6 border-t pt-4">
                {#if newToken}
                    <div class="rounded-lg border border-primary/40 bg-primary/5 p-4" role="status">
                        <p class="text-sm font-medium">Token "{newToken.name}" is ready</p>
                        <p class="mt-1 text-sm text-muted-foreground">Copy it now. You cannot see this token again.</p>
                        <div class="mt-3 flex items-center gap-2">
                            <code
                                class="min-w-0 flex-1 rounded-md border bg-background px-3 py-2 font-mono text-sm break-all select-all"
                                data-testid="new-cli-token"
                            >
                                {newToken.token}
                            </code>
                            <Button type="button" variant="outline" onclick={() => copyToken(newToken.token)}>
                                {#if copyState === 'copied'}<Check class="size-4" />Copied{:else}<Copy
                                        class="size-4"
                                    />Copy{/if}
                            </Button>
                        </div>
                        {#if copyState === 'failed'}
                            <p class="mt-2 text-sm text-destructive">
                                The copy did not work. Select and copy it by hand.
                            </p>
                        {/if}
                    </div>
                {/if}

                <Form
                    action="/settings/cli-tokens"
                    method="post"
                    resetOnSuccess
                    options={{ preserveScroll: true }}
                    class="flex flex-col gap-1.5"
                >
                    {#snippet children({ errors, processing: creating })}
                        <Label for="token-name">Token name</Label>
                        <div class="flex gap-2">
                            <Input
                                id="token-name"
                                name="name"
                                required
                                maxlength={60}
                                placeholder="For example: work laptop"
                                aria-invalid={Boolean(errors.name)}
                            />
                            <Button type="submit" disabled={creating}>
                                <KeyRound class="size-4" />
                                Create token
                            </Button>
                        </div>
                        {#if errors.name}<p class="text-xs text-destructive">{errors.name}</p>{/if}
                    {/snippet}
                </Form>

                {#if cliTokens.length === 0}
                    <p class="text-sm text-muted-foreground">You have no CLI tokens.</p>
                {:else}
                    <ul class="divide-y rounded-lg border" aria-label="CLI tokens">
                        {#each cliTokens as token (token.id)}
                            <li class="flex items-center gap-3 px-4 py-3">
                                <div class="min-w-0 flex-1">
                                    <p class="truncate text-sm font-medium">{token.name}</p>
                                    <p class="text-xs text-muted-foreground">
                                        Made {dateFormat.format(new Date(token.createdAt))} · {token.lastUsedAt
                                            ? `Last used ${dateFormat.format(new Date(token.lastUsedAt))}`
                                            : 'Never used'}
                                    </p>
                                </div>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    aria-label={`Revoke ${token.name}`}
                                    onclick={() => (revoking = token)}
                                >
                                    <Trash2 class="size-4" />
                                    Revoke
                                </Button>
                            </li>
                        {/each}
                    </ul>
                {/if}
            </div>
        </section>
    </div>

    <ConfirmDeleteDialog
        open={revoking !== null}
        title="Revoke token"
        confirmLabel="Revoke token"
        {processing}
        onConfirm={revoke}
        onCancel={() => (revoking = null)}
    >
        The CLI that uses <span class="font-medium text-foreground">{revoking?.name}</span> stops working. You cannot undo
        this.
    </ConfirmDeleteDialog>
</AppLayout>
