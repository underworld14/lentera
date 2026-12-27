import type { Completion } from '@/types/progress';
import { signedOut, signedOutMessage } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

export type RunMode = 'run' | 'submit';
export type RunStatus = 'queued' | 'running' | 'passed' | 'failed' | 'error' | 'stopped';
export type RunOutcome = '' | 'passed' | 'failed' | 'wrong_output' | 'time_limit' | 'memory_limit' | 'no_check';

export interface RunState {
    id: number;
    mode: RunMode;
    status: RunStatus;
    outcome: RunOutcome;
    output: string;
    outputCut: boolean;
    expected: string;
    got: string;
    xp: number;
    completed: boolean;
    completion?: Completion;
    // practice is set when a practice submit became a rated or unrated attempt.
    practice?: PracticeAttempt;
}

export interface PracticeAttempt {
    problemId: number;
    passed: boolean;
    rated: boolean;
    expected: number;
    ratingChange: number;
    review: boolean;
    nextReview: string | null;
}

export interface RunFile {
    name: string;
    content: string;
}

export class RunError extends Error {}

const finalStatuses: RunStatus[] = ['passed', 'failed', 'error', 'stopped'];

export function isFinal(state: RunState | null): boolean {
    return !!state && finalStatuses.includes(state.status);
}

// requestStop asks the server to stop a run (the Stop button). The worker
// kills the code in the sandbox. It returns the new state, or null on an error.
export async function requestStop(id: number): Promise<RunState | null> {
    try {
        const response = await fetch(`/runs/${id}/stop`, {
            method: 'POST',
            headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
        });
        if (signedOut(response)) return null;
        return response.ok ? ((await response.json()) as RunState) : null;
    } catch {
        return null;
    }
}

type StartOptions = {
    mode: RunMode;
    files: RunFile[];
    onState: (state: RunState) => void;
} & ({ course: string; lesson: string } | { url: string; language: string });

// startRun sends the code to POST /runs, or to the url of a practice problem,
// and reads the events of the run until the run has a result. It gives back
// a function that stops the reading.
export async function startRun(options: StartOptions): Promise<() => void> {
    const { mode, files, onState } = options;
    const url = 'url' in options ? options.url : '/runs';
    const target =
        'url' in options ? { language: options.language } : { course: options.course, lesson: options.lesson };
    let response: Response;
    try {
        response = await fetch(url, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                Accept: 'application/json',
                'X-XSRF-TOKEN': xsrfToken(),
            },
            body: JSON.stringify({ ...target, mode, files }),
        });
    } catch {
        throw new RunError('The code was not sent. Make sure that you are online.');
    }
    if (signedOut(response)) {
        throw new RunError(signedOutMessage);
    }
    if (response.status === 422 || response.status === 429) {
        const body = await response.json().catch(() => ({}));
        const errors = (body?.errors ?? {}) as Record<string, string[]>;
        throw new RunError(Object.values(errors)[0]?.[0] ?? body?.message ?? 'The code was not sent.');
    }
    if (!response.ok) {
        throw new RunError('The code was not sent. Try again.');
    }
    const started = (await response.json()) as { id: number; status: RunStatus; events: string };

    const source = new EventSource(started.events);
    const read = (event: MessageEvent) => {
        const state = JSON.parse(event.data) as RunState;
        onState(state);
        if (isFinal(state)) source.close();
    };
    for (const name of ['queued', 'running', ...finalStatuses]) {
        source.addEventListener(name, read as EventListener);
    }
    source.addEventListener('timeout', () => {
        source.close();
        onState({
            ...emptyState(started.id, mode),
            status: 'error',
            output: 'The run takes too long. Reload the page.',
        });
    });
    source.onerror = () => {
        // The server closes the stream after the result. That is not an error.
        if (source.readyState === EventSource.CLOSED) return;
        source.close();
        onState({ ...emptyState(started.id, mode), status: 'error', output: 'The connection stopped. Try again.' });
    };
    return () => source.close();
}

export function emptyState(id: number, mode: RunMode): RunState {
    return {
        id,
        mode,
        status: 'queued',
        outcome: '',
        output: '',
        outputCut: false,
        expected: '',
        got: '',
        xp: 0,
        completed: false,
    };
}

// failingTests finds the names of failed tests in the output of go test and
// pytest.
export function failingTests(output: string): string[] {
    const names = new Set<string>();
    for (const match of output.matchAll(/^\s*--- FAIL: (\S+)/gm)) names.add(match[1]);
    for (const match of output.matchAll(/^FAILED \S*?::(\S+)/gm)) names.add(match[1]);
    return [...names];
}

// failingCases finds the failed cases of a table test: the pytest id in
// brackets, the Go subtest (Go puts _ in place of a space) and the "FAIL
// <case>" line of a practice TypeScript test.
export function failingCases(output: string): string[] {
    const names = new Set<string>();
    for (const match of output.matchAll(/^FAILED \S*?::\w+\[(.*?)\](?: - |$)/gm)) names.add(match[1]);
    for (const match of output.matchAll(/^\s*--- FAIL: \w+\/(\S+)/gm)) {
        names.add(match[1]);
        names.add(match[1].replace(/_/g, ' '));
    }
    for (const match of output.matchAll(/^FAIL (.+)$/gm)) names.add(match[1].trim());
    return [...names];
}

// caseNames finds the case descriptions of a practice table test, so that
// each case is one row. It gives an empty list for other test files.
export function caseNames(files: RunFile[]): string[] {
    const names: string[] = [];
    const described = (list: unknown) =>
        Array.isArray(list)
            ? list.map((c) => (c as { description?: unknown }).description).filter((d) => typeof d === 'string')
            : [];
    for (const file of files) {
        try {
            const python = file.content.match(/^CASES = json\.loads\(("(?:[^"\\]|\\.)*")\)/m);
            if (python) {
                names.push(...described(JSON.parse(JSON.parse(python[1]))));
                continue;
            }
            const typescript = file.content.match(/^const cases(?::[^=]*)? = (\[[\s\S]*?\n\]);/m);
            if (typescript) {
                names.push(...described(JSON.parse(typescript[1])));
                continue;
            }
            if (/^\tcases := \[\]struct \{\n\t\tname string/m.test(file.content)) {
                for (const match of file.content.matchAll(/^\t\t\{("(?:[^"\\]|\\.)*"),/gm))
                    names.push(JSON.parse(match[1]));
            }
        } catch {
            // A file that does not parse lists its test functions.
        }
    }
    return names;
}

// passingTests finds the names of passed tests in verbose test output.
export function passingTests(output: string): string[] {
    const names = new Set<string>();
    for (const match of output.matchAll(/^\s*--- PASS: (\S+)/gm)) names.add(match[1]);
    for (const match of output.matchAll(/::(\S+) PASSED/gm)) names.add(match[1]);
    return [...names];
}

// testNames finds the test names in test files, so the page can list them
// before and after a run.
export function testNames(files: RunFile[]): string[] {
    const names: string[] = [];
    for (const file of files) {
        const patterns = [/^func (Test\w+)\(/gm, /^\s*def (test_\w+)\(/gm, /^\s*(?:test|it)\(\s*['"`](.+?)['"`]/gm];
        for (const pattern of patterns) {
            for (const match of file.content.matchAll(pattern)) names.push(match[1]);
        }
    }
    return names;
}

// OutputLine is one line number of a wrong output. expected or got is null
// when that side has no line with this number.
export interface OutputLine {
    number: number;
    expected: string | null;
    got: string | null;
    same: boolean;
}

// outputLines splits output as runner.SameOutput compares it: line ends and
// trailing space at the end of each line and of the text do not count.
function outputLines(text: string): string[] {
    const lines = text
        .replace(/\r\n/g, '\n')
        .split('\n')
        .map((line) => line.replace(/[ \t]+$/, ''));
    while (lines.length && lines[lines.length - 1] === '') lines.pop();
    return lines;
}

// compareLines pairs the expected and the actual output by line number.
export function compareLines(expected: string, got: string): OutputLine[] {
    const want = outputLines(expected);
    const have = outputLines(got);
    return Array.from({ length: Math.max(want.length, have.length) }, (_, i) => ({
        number: i + 1,
        expected: want[i] ?? null,
        got: have[i] ?? null,
        same: want[i] === have[i],
    }));
}
