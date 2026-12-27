<script lang="ts" module>
    export type StudentAction = 'reset' | 'disable' | 'enable' | 'delete';

    const pending: Record<StudentAction, string> = {
        reset: 'Resetting…',
        disable: 'Disabling…',
        enable: 'Enabling…',
        delete: 'Deleting…',
    };
    const failed: Record<StudentAction, string> = {
        reset: "Couldn't reset the password. Try again.",
        disable: "Couldn't disable the student. Try again.",
        enable: "Couldn't enable the student. Try again.",
        delete: "Couldn't delete the student. Try again.",
    };
</script>

<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { RefreshCw, TriangleAlert } from '@lucide/svelte';
    import { untrack } from 'svelte';

    import CopyButton from '@/components/admin/CopyButton.svelte';
    import { Button } from '@/components/ui/button';
    import * as Dialog from '@/components/ui/dialog';
    import { Input } from '@/components/ui/input';
    import { Label } from '@/components/ui/label';
    import { firstName, generatePassword, type StudentRow } from '@/lib/students';

    // The dialogs of the actions on one student: reset password, disable,
    // enable and delete. The page sets student and action to open one.
    let {
        student = $bindable(null),
        action = $bindable(null),
    }: { student?: StudentRow | null; action?: StudentAction | null } = $props();

    let password = $state('');
    let typed = $state('');
    let error = $state('');
    let processing = $state(false);
    // The dialog keeps showing the last student and action while it closes,
    // so the content does not go blank during the close animation.
    let view = $state<{ student: StudentRow; action: StudentAction } | null>(null);

    const open = $derived(student !== null && action !== null);
    const first = $derived(view ? firstName(view.student.name) : '');
    const emailMatches = $derived(view !== null && typed.trim().toLowerCase() === view.student.email.toLowerCase());

    $effect(() => {
        if (student && action) {
            const next = { student, action };
            untrack(() => {
                view = next;
                password = generatePassword();
                typed = '';
                error = '';
            });
        }
    });

    function close() {
        if (processing) return;
        action = null;
    }

    function send(method: 'post' | 'put' | 'delete', url: string, data: Record<string, string> = {}) {
        if (processing) return;
        processing = true;
        error = '';
        const options = {
            preserveScroll: true,
            onFinish: () => (processing = false),
            onError: (errors: Record<string, string>) =>
                (error = Object.values(errors)[0] ?? (view ? failed[view.action] : '')),
            onSuccess: () => {
                processing = false;
                close();
            },
        };
        if (method === 'post') router.post(url, data, options);
        if (method === 'put') router.put(url, data, options);
        if (method === 'delete') router.delete(url, { ...options, data });
    }

    function confirm(event: SubmitEvent) {
        event.preventDefault();
        if (!view || processing) return;
        const base = `/admin/students/${view.student.id}`;
        if (view.action === 'reset') send('put', `${base}/password`, { password });
        if (view.action === 'disable') send('post', `${base}/disable`);
        if (view.action === 'enable') send('post', `${base}/enable`);
        if (view.action === 'delete' && emailMatches) send('delete', base, { email: typed.trim() });
    }
</script>

<Dialog.Root
    {open}
    onOpenChange={(next) => {
        if (!next) close();
    }}
>
    <Dialog.Content
        showCloseButton={false}
        class="gap-0 p-0 sm:max-w-[420px]"
        escapeKeydownBehavior={processing ? 'ignore' : 'close'}
        interactOutsideBehavior={processing ? 'ignore' : 'close'}
    >
        {#if view}
            {@const student = view.student}
            {@const action = view.action}
            <form onsubmit={confirm}>
                <Dialog.Header class="px-5 pt-5 pb-4">
                    <Dialog.Title>
                        {#if action === 'reset'}Reset password for {student.name}?
                        {:else if action === 'disable'}Disable {student.name}?
                        {:else if action === 'enable'}Enable {student.name}?
                        {:else}Delete {student.name}?{/if}
                    </Dialog.Title>
                    {#if action === 'disable'}
                        <Dialog.Description>
                            {first} cannot sign in until you enable the account. All learning data stays.
                        </Dialog.Description>
                    {:else if action === 'enable'}
                        <Dialog.Description>{first} can sign in again with the same password.</Dialog.Description>
                    {:else}
                        <Dialog.Description class="sr-only">Confirm the action on {student.name}.</Dialog.Description>
                    {/if}
                </Dialog.Header>

                {#if action === 'reset'}
                    <div class="flex flex-col gap-3 px-5 pb-5">
                        <div class="flex flex-col gap-1.5">
                            <Label for="temporary-password" class="text-[13px]">Temporary password</Label>
                            <div class="flex h-11 items-center gap-1 rounded-[10px] bg-muted pr-1.5 pl-3.5">
                                <input
                                    id="temporary-password"
                                    readonly
                                    value={password}
                                    class="min-w-0 flex-1 truncate rounded bg-transparent font-mono text-sm outline-none focus-visible:outline-2 focus-visible:outline-ring"
                                />
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    class="size-8"
                                    aria-label="Generate a new password"
                                    disabled={processing}
                                    onclick={() => (password = generatePassword())}
                                >
                                    <RefreshCw />
                                </Button>
                                <CopyButton text={password} size="sm" />
                            </div>
                        </div>
                        <p class="text-sm text-muted-foreground">{first} changes it at next sign-in.</p>
                    </div>
                {:else if action === 'delete'}
                    <div class="flex flex-col gap-4 px-5 pb-5">
                        <div
                            class="flex items-start gap-2.5 rounded-lg bg-destructive-bg px-3.5 py-3 text-sm text-destructive"
                        >
                            <TriangleAlert class="mt-0.5 size-4 flex-none" />
                            <span>This permanently deletes the account and all learning data.</span>
                        </div>
                        <div class="flex flex-col gap-1.5">
                            <Label for="delete-confirm">
                                <span>Type <span class="font-mono font-normal">{student.email}</span> to confirm</span>
                            </Label>
                            <Input id="delete-confirm" bind:value={typed} autocomplete="off" spellcheck={false} />
                        </div>
                    </div>
                {/if}

                {#if error}
                    <p role="alert" class="px-5 pb-4 text-[13px] text-destructive">{error}</p>
                {/if}

                <Dialog.Footer class="m-0 border-t px-5 py-3">
                    <!-- svelte-ignore a11y_autofocus -->
                    <Button
                        type="button"
                        variant="outline"
                        onclick={close}
                        disabled={processing}
                        autofocus={action === 'delete'}
                    >
                        Cancel
                    </Button>
                    {#if action === 'delete'}
                        <Button
                            type="submit"
                            class="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                            disabled={processing || !emailMatches}
                        >
                            {processing ? pending.delete : 'Delete student'}
                        </Button>
                    {:else}
                        <Button type="submit" disabled={processing}>
                            {#if processing}{pending[action]}
                            {:else if action === 'reset'}Reset password
                            {:else if action === 'disable'}Disable student
                            {:else}Enable student{/if}
                        </Button>
                    {/if}
                </Dialog.Footer>
            </form>
        {/if}
    </Dialog.Content>
</Dialog.Root>
