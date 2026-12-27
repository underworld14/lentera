<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { ArrowRight } from '@lucide/svelte';
    import { untrack } from 'svelte';

    import ChoiceCard from '@/components/practice/ChoiceCard.svelte';
    import LenteraLogo from '@/components/shell/LenteraLogo.svelte';
    import ThemeToggle from '@/components/shell/ThemeToggle.svelte';
    import { Button } from '@/components/ui/button';
    import { Input } from '@/components/ui/input';
    import { Label } from '@/components/ui/label';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { languageNames } from '@/types/practice';

    let {
        name: startName,
        dailyGoal,
        dailyGoals,
        languages,
        placementSize,
    }: {
        name: string;
        dailyGoal: number;
        dailyGoals: number[];
        languages: string[];
        placementSize: number;
    } = $props();

    let name = $state(untrack(() => startName));
    let goal = $state(untrack(() => dailyGoal));
    let experience = $state<'new' | 'coder' | ''>('');
    let language = $state(untrack(() => languages[0]));
    let errors = $state<Record<string, string>>({});
    let processing = $state(false);

    const goalNames: Record<number, string> = { 20: 'Light', 50: 'Steady', 100: 'Intense' };

    function submit(event: SubmitEvent) {
        event.preventDefault();
        if (!experience) {
            errors = { experience: 'Pick how much you code.' };
            return;
        }
        router.post(
            '/onboarding',
            { name, dailyGoal: goal, experience, language },
            {
                onStart: () => (processing = true),
                onFinish: () => (processing = false),
                onError: (e) => (errors = e as Record<string, string>),
            },
        );
    }

    function skip() {
        router.delete('/onboarding');
    }

    const heading = 'mb-3 text-xl font-semibold tracking-[-0.01em]';
</script>

<AppLayout>
    {#snippet header()}
        <header class="sticky top-0 z-40 flex h-[60px] flex-none items-center gap-3 border-b bg-card px-4 sm:px-6">
            <span class="flex items-center gap-2.5 text-[17px] font-semibold tracking-[-0.02em]">
                <LenteraLogo size={24} /> lentera
            </span>
            <span class="flex-1"></span>
            <ThemeToggle />
            <Button type="button" variant="ghost" onclick={skip} data-testid="onboarding-skip">Skip</Button>
        </header>
    {/snippet}

    <form class="mx-auto flex max-w-[832px] flex-col gap-10 pb-10" onsubmit={submit} data-testid="onboarding">
        <section>
            <h1 class="mb-5 text-3xl font-semibold tracking-[-0.03em]">What should we call you?</h1>
            <Label for="name" class="mb-2 text-[13px] text-muted-foreground">Your name</Label>
            <Input
                id="name"
                bind:value={name}
                required
                maxlength={255}
                autocomplete="name"
                class="h-12 max-w-md text-base"
                aria-invalid={Boolean(errors.name)}
            />
            {#if errors.name}<p class="mt-1.5 text-xs text-destructive">{errors.name}</p>{/if}
        </section>

        <section>
            <h2 class={heading} id="goal-label">Pick a daily goal</h2>
            <div class="grid gap-3 sm:grid-cols-3" role="radiogroup" aria-labelledby="goal-label">
                {#each dailyGoals as option (option)}
                    <ChoiceCard
                        checked={goal === option}
                        onselect={() => (goal = option)}
                        title={`${option} XP a day`}
                        detail={goalNames[option] ?? ''}
                        testid={`goal-${option}`}
                    />
                {/each}
            </div>
            <p class="mt-3 text-[13px] text-muted-foreground">You can change it later in Settings.</p>
            {#if errors.dailyGoal}<p class="mt-1.5 text-xs text-destructive">{errors.dailyGoal}</p>{/if}
        </section>

        <section>
            <h2 class={heading} id="experience-label">How much do you code?</h2>
            <div class="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-labelledby="experience-label">
                <ChoiceCard
                    checked={experience === 'new'}
                    onselect={() => (experience = 'new')}
                    title="I am new to code"
                    detail="Start at lesson 1. You begin as Beginner."
                    testid="experience-new"
                />
                <ChoiceCard
                    checked={experience === 'coder'}
                    onselect={() => (experience = 'coder')}
                    title="I can code"
                    detail={`Solve ${placementSize} short problems. They set your starting role.`}
                    testid="experience-coder"
                />
            </div>
            {#if errors.experience}<p class="mt-1.5 text-xs text-destructive">{errors.experience}</p>{/if}
        </section>

        {#if experience === 'coder'}
            <section>
                <h2 class={heading} id="language-label">Placement language</h2>
                <div class="grid gap-3 sm:grid-cols-3" role="radiogroup" aria-labelledby="language-label">
                    {#each languages as option (option)}
                        <ChoiceCard
                            checked={language === option}
                            onselect={() => (language = option)}
                            title={languageNames[option] ?? option}
                            testid={`language-${option}`}
                        />
                    {/each}
                </div>
                {#if errors.language}<p class="mt-1.5 text-xs text-destructive">{errors.language}</p>{/if}
            </section>
        {/if}

        <div class="flex flex-col-reverse items-stretch gap-3 sm:flex-row sm:items-center sm:justify-end">
            <Button type="submit" class="h-12 px-7 text-[15px]" disabled={processing} data-testid="onboarding-submit">
                {experience === 'coder' ? 'Start placement' : 'Start lesson 1'}
                <ArrowRight class="size-4" />
            </Button>
        </div>
    </form>
</AppLayout>
