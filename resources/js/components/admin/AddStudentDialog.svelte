<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { CircleAlert, CircleCheck, RefreshCw } from '@lucide/svelte';
    import { tick, untrack } from 'svelte';

    import CopyButton from '@/components/admin/CopyButton.svelte';
    import PasswordInput from '@/components/PasswordInput.svelte';
    import { Button } from '@/components/ui/button';
    import * as Dialog from '@/components/ui/dialog';
    import { Input } from '@/components/ui/input';
    import { Label } from '@/components/ui/label';
    import { firstName, generatePassword } from '@/lib/students';

    let { open = $bindable(false) }: { open?: boolean } = $props();

    let name = $state('');
    let email = $state('');
    let password = $state(generatePassword());
    let errors = $state<Record<string, string>>({});
    let processing = $state(false);
    // After the save, the dialog shows the email and the password one time.
    let added = $state<{ name: string; email: string; password: string } | null>(null);
    let copyButton = $state<HTMLButtonElement | null>(null);

    // The fields go when the dialog opens, so the close animation keeps its content.
    $effect(() => {
        if (open) untrack(reset);
    });

    function reset() {
        name = '';
        email = '';
        password = generatePassword();
        errors = {};
        added = null;
    }

    function close() {
        if (processing) return;
        open = false;
    }

    async function focusFirstError() {
        await tick();
        for (const field of ['name', 'email', 'password']) {
            if (errors[field]) return document.getElementById(`student-${field}`)?.focus();
        }
    }

    function submit(event: SubmitEvent) {
        event.preventDefault();
        if (processing) return;
        processing = true;
        const sent = { name: name.trim(), email: email.trim(), password };
        router.post('/admin/students', sent, {
            preserveScroll: true,
            onFinish: () => (processing = false),
            onError: (e) => {
                errors = e;
                focusFirstError();
            },
            onSuccess: async () => {
                errors = {};
                // The server keeps the email trimmed and in lower case.
                added = { ...sent, email: sent.email.toLowerCase() };
                await tick();
                copyButton?.focus();
            },
        });
    }
</script>

{#snippet fieldError(id: string, message: string)}
    <p {id} role="alert" class="flex items-center gap-1.5 text-[13px] text-destructive">
        <CircleAlert class="size-3.5 flex-none" />
        {message}
    </p>
{/snippet}

<Dialog.Root
    {open}
    onOpenChange={(next) => {
        if (!next) close();
    }}
>
    <Dialog.Content
        showCloseButton={false}
        class="gap-0 p-0 sm:max-w-[420px]"
        escapeKeydownBehavior={processing || added ? 'ignore' : 'close'}
        interactOutsideBehavior={processing || added ? 'ignore' : 'close'}
    >
        {#if added}
            <Dialog.Header class="px-5 pt-5 pb-4">
                <Dialog.Title class="flex items-center gap-2">
                    <CircleCheck class="size-5 text-success" />
                    Student added
                </Dialog.Title>
                <Dialog.Description class="sr-only">The sign-in details of {added.name}.</Dialog.Description>
            </Dialog.Header>
            <div class="flex flex-col gap-3 px-5 pb-5">
                <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-lg bg-muted px-4 py-3 text-sm">
                    <dt class="text-muted-foreground">Email</dt>
                    <dd class="min-w-0 [overflow-wrap:anywhere]">{added.email}</dd>
                    <dt class="text-muted-foreground">Temporary password</dt>
                    <dd class="font-mono">{added.password}</dd>
                </dl>
                <p class="text-sm text-muted-foreground">
                    Shown once. {firstName(added.name)} changes the password at first sign-in.
                </p>
            </div>
            <Dialog.Footer class="m-0 border-t px-5 py-3">
                <Button type="button" variant="outline" onclick={close}>Close</Button>
                <CopyButton
                    bind:ref={copyButton}
                    variant="default"
                    label="Copy email and password"
                    text={`Email: ${added.email}\nPassword: ${added.password}`}
                />
            </Dialog.Footer>
        {:else}
            <form onsubmit={submit} novalidate>
                <Dialog.Header class="px-5 pt-5 pb-4">
                    <Dialog.Title>Add student</Dialog.Title>
                    <Dialog.Description class="sr-only">
                        The student signs in with this email and temporary password.
                    </Dialog.Description>
                </Dialog.Header>
                <div class="flex flex-col gap-4 px-5 pb-5">
                    <div class="flex flex-col gap-1.5">
                        <Label for="student-name">Name</Label>
                        <Input
                            id="student-name"
                            bind:value={name}
                            required
                            autocomplete="off"
                            aria-invalid={Boolean(errors.name)}
                            aria-describedby={errors.name ? 'student-name-error' : undefined}
                        />
                        {#if errors.name}{@render fieldError('student-name-error', errors.name)}{/if}
                    </div>
                    <div class="flex flex-col gap-1.5">
                        <Label for="student-email">Email</Label>
                        <Input
                            id="student-email"
                            type="email"
                            bind:value={email}
                            required
                            autocomplete="off"
                            aria-invalid={Boolean(errors.email)}
                            aria-describedby={errors.email ? 'student-email-error' : undefined}
                        />
                        {#if errors.email}{@render fieldError('student-email-error', errors.email)}{/if}
                    </div>
                    <div class="flex flex-col gap-1.5">
                        <Label for="student-password">Temporary password</Label>
                        <div class="flex gap-2">
                            <PasswordInput
                                id="student-password"
                                bind:value={password}
                                mono
                                initiallyShown
                                required
                                minlength={8}
                                autocomplete="off"
                                data-1p-ignore
                                data-lpignore="true"
                                data-bwignore
                                aria-invalid={Boolean(errors.password)}
                                aria-describedby={errors.password ? 'student-password-error' : undefined}
                            />
                            <Button type="button" variant="outline" onclick={() => (password = generatePassword())}>
                                <RefreshCw />
                                Generate
                            </Button>
                        </div>
                        {#if errors.password}{@render fieldError('student-password-error', errors.password)}{/if}
                    </div>
                </div>
                <Dialog.Footer class="m-0 border-t px-5 py-3">
                    <Button type="button" variant="outline" onclick={close} disabled={processing}>Cancel</Button>
                    <Button type="submit" disabled={processing}>{processing ? 'Adding…' : 'Add student'}</Button>
                </Dialog.Footer>
            </form>
        {/if}
    </Dialog.Content>
</Dialog.Root>
