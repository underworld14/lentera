import { signedOut, signedOutMessage } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

export type TutorStatus = 'idle' | 'streaming' | 'done' | 'offline' | 'limited' | 'error';

export type TutorQuestion = {
    question: string;
    courseSlug?: string;
    lessonId?: string;
    // The reader sends the selected text. The challenge page sends the code
    // and the latest test output.
    selection?: string;
    files?: { name: string; content: string }[];
    output?: string;
    history?: { role: 'user' | 'assistant'; content: string }[];
    // reveal is true after the learner confirms that they want the full
    // solution. Without it, the server gives the solution only after three
    // failed runs of the lesson.
    reveal?: boolean;
};

export type TutorResult = {
    status: Exclude<TutorStatus, 'idle' | 'streaming'>;
    message?: string;
};

type Handlers = {
    onDelta: (text: string) => void;
    signal?: AbortSignal;
};

// askTutor posts a question and reads the server-sent events of the answer.
// It never sees the LLM key: the server holds it.
export async function askTutor(question: TutorQuestion, { onDelta, signal }: Handlers): Promise<TutorResult> {
    if (!navigator.onLine) {
        return { status: 'offline' };
    }

    let response: Response;
    try {
        response = await fetch('/tutor/answers', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                Accept: 'text/event-stream',
                'X-XSRF-TOKEN': xsrfToken(),
            },
            body: JSON.stringify(question),
            signal,
        });
    } catch {
        return { status: signal?.aborted ? 'done' : 'offline' };
    }

    if (signedOut(response)) {
        return { status: 'error', message: signedOutMessage };
    }
    if (response.status === 422 || response.status === 429) {
        const body = await response.json().catch(() => ({}));
        const message: string | undefined = body?.errors?.question?.[0] ?? body?.errors?.lessonId?.[0] ?? body?.message;
        return { status: 'limited', message };
    }
    if (!response.ok || response.redirected || !response.body) {
        return { status: 'error' };
    }

    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    let result: TutorResult = { status: 'done' };
    try {
        for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buffer += value;
            let end = buffer.indexOf('\n\n');
            while (end !== -1) {
                const event = parseEvent(buffer.slice(0, end));
                buffer = buffer.slice(end + 2);
                end = buffer.indexOf('\n\n');
                if (event.name === 'delta') onDelta(event.data);
                if (event.name === 'offline') result = { status: 'offline', message: event.data };
                if (event.name === 'error') result = { status: 'error', message: event.data };
            }
        }
    } catch {
        return signal?.aborted ? result : { status: 'offline' };
    }
    return result;
}

function parseEvent(block: string): { name: string; data: string } {
    let name = 'message';
    const data: string[] = [];
    for (const line of block.split('\n')) {
        if (line.startsWith('event:')) name = line.slice(6).trim();
        else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''));
    }
    return { name, data: data.join('\n') };
}
