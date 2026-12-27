<script lang="ts">
    import { Form } from '@inertiajs/svelte';
    import { ModeWatcher } from 'mode-watcher';

    import PasswordInput from '@/components/PasswordInput.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import { Button } from '@/components/ui/button';
    import { Label } from '@/components/ui/label';
</script>

<ModeWatcher />

<main class="flex min-h-screen flex-col items-center justify-center gap-6 bg-background px-6 py-12 text-foreground">
    <span class="flex items-center gap-2 text-base font-semibold tracking-tight">
        <LenteraLogo />
        lentera
    </span>

    <Form
        action="/password/new"
        method="put"
        class="flex w-full max-w-[400px] flex-col gap-5 rounded-xl bg-card p-7 shadow-sm"
    >
        {#snippet children({ errors, processing })}
            <div class="flex flex-col gap-1.5">
                <h1 class="text-2xl leading-tight font-semibold tracking-tight">Set a new password</h1>
                <p class="text-sm text-muted-foreground">Replace your temporary password to continue.</p>
            </div>

            <div class="flex flex-col gap-1.5">
                <Label for="password">New password</Label>
                <!-- svelte-ignore a11y_autofocus -->
                <PasswordInput
                    id="password"
                    name="password"
                    required
                    autofocus
                    minlength={8}
                    autocomplete="new-password"
                    aria-describedby={errors.password ? 'password-error' : 'password-hint'}
                    aria-invalid={Boolean(errors.password)}
                />
                {#if errors.password}
                    <p id="password-error" role="alert" class="text-[13px] text-destructive">{errors.password}</p>
                {:else}
                    <p id="password-hint" class="text-[13px] text-muted-foreground">At least 8 characters</p>
                {/if}
            </div>

            <div class="flex flex-col gap-1.5">
                <Label for="password_confirmation">Confirm password</Label>
                <PasswordInput
                    id="password_confirmation"
                    name="password_confirmation"
                    required
                    autocomplete="new-password"
                    aria-invalid={Boolean(errors.password_confirmation)}
                    aria-describedby={errors.password_confirmation ? 'password-confirmation-error' : undefined}
                />
                {#if errors.password_confirmation}
                    <p id="password-confirmation-error" role="alert" class="text-[13px] text-destructive">
                        {errors.password_confirmation}
                    </p>
                {/if}
            </div>

            <Button type="submit" class="h-11 text-[15px]" disabled={processing}>
                {processing ? 'Saving…' : 'Save password'}
            </Button>
        {/snippet}
    </Form>
</main>
