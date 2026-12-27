import { normalize } from './languages';
import { signedOut, signedOutMessage } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

const formatted = ['go', 'python', 'javascript', 'typescript'];

// canFormat tells if the runner image has a formatter for the language:
// gofmt, ruff format or prettier.
export function canFormat(language: string): boolean {
    return formatted.includes(normalize(language));
}

// formatCode sends code to POST /formats. The server formats it in the
// sandbox. It throws an Error with a message for the user when the code
// was not formatted.
export async function formatCode(language: string, code: string): Promise<{ code: string; changed: boolean }> {
    let response: Response;
    try {
        response = await fetch('/formats', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
            body: JSON.stringify({ language: normalize(language), code }),
        });
    } catch {
        throw new Error('The code was not formatted. Make sure that you are online.');
    }
    if (signedOut(response)) throw new Error(signedOutMessage);
    if (response.status === 422 || response.status === 429) {
        const body = await response.json().catch(() => ({}));
        const errors = (body?.errors ?? {}) as Record<string, string[]>;
        throw new Error(Object.values(errors)[0]?.[0] ?? 'The code was not formatted.');
    }
    if (!response.ok) throw new Error('The code was not formatted. Try again.');
    return response.json();
}
