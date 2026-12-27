// xsrfToken reads the XSRF-TOKEN cookie for fetch requests. Inertia requests
// send it by themselves.
export function xsrfToken(): string {
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}
