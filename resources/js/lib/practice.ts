import { signedOut, signedOutMessage } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';
import type { PracticeResult } from '@/types/practice';

const resultKey = 'lentera:practice:result';

// RequestError is a failed JSON request. It keeps the status and the body, so
// a page can show a special state, for example when the tutor is offline.
export class RequestError extends Error {
    constructor(
        message: string,
        readonly status: number,
        readonly data: Record<string, unknown>,
    ) {
        super(message);
    }
}

// sendJSON sends a JSON request with the XSRF token and gives back the JSON
// body. It throws a RequestError with the first validation message.
export async function sendJSON<T>(url: string, method: string, body?: unknown): Promise<T> {
    let response: Response;
    try {
        response = await fetch(url, {
            method,
            headers: {
                'Content-Type': 'application/json',
                Accept: 'application/json',
                'X-XSRF-TOKEN': xsrfToken(),
            },
            body: body === undefined ? undefined : JSON.stringify(body),
        });
    } catch {
        throw new Error('The request was not sent. Make sure that you are online.');
    }
    const data = await response.json().catch(() => ({}));
    if (signedOut(response)) {
        throw new RequestError(signedOutMessage, response.status, data);
    }
    if (!response.ok) {
        const errors = (data?.errors ?? {}) as Record<string, string[]>;
        throw new RequestError(
            Object.values(errors)[0]?.[0] ?? data?.message ?? 'The request failed. Try again.',
            response.status,
            data,
        );
    }
    return data as T;
}

// keepResult keeps the result of a submit for the next page, which shows it.
export function keepResult(result: PracticeResult) {
    try {
        sessionStorage.setItem(resultKey, JSON.stringify(result));
    } catch {
        // The toast is optional.
    }
}

// takeResult gives back the kept result once.
export function takeResult(): PracticeResult | null {
    try {
        const value = sessionStorage.getItem(resultKey);
        sessionStorage.removeItem(resultKey);
        return value ? (JSON.parse(value) as PracticeResult) : null;
    } catch {
        return null;
    }
}
