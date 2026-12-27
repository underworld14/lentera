import { signedOut } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

export type SavedMessage = { role: 'user' | 'assistant'; content: string; selection?: string };
// answering is true while the server makes an answer, for example when the
// learner reloads the page before the answer is complete.
export type SavedChat = { messages: SavedMessage[]; answering: boolean };

const chatUrl = (course: string, lesson: string) => `/courses/${course}/lessons/${lesson}/tutor-chat`;

export async function loadTutorChat(course: string, lesson: string, signal?: AbortSignal): Promise<SavedChat> {
    const response = await fetch(chatUrl(course, lesson), { headers: { Accept: 'application/json' }, signal });
    if (signedOut(response) || !response.ok) {
        throw new Error(`tutor chat request failed: ${response.status}`);
    }
    return (await response.json()) as SavedChat;
}

export async function deleteTutorChat(course: string, lesson: string): Promise<{ ok: boolean; message?: string }> {
    try {
        const response = await fetch(chatUrl(course, lesson), {
            method: 'DELETE',
            headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
        });
        if (signedOut(response)) return { ok: false };
        if (response.status === 422) {
            const body = await response.json().catch(() => ({}));
            return { ok: false, message: body?.errors?.question?.[0] };
        }
        return { ok: response.ok };
    } catch {
        return { ok: false };
    }
}
