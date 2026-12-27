"""pyfetch for the Lentera sandbox.

In Pyodide, pyfetch wraps the fetch() of the browser. Here it uses urllib in a
thread, so the lesson code stays async. It covers what the lessons use: the
method, headers and body options, and the status, headers, json(), text() and
bytes() of the response. Like fetch(), an HTTP error status is a normal
response, and a network failure raises OSError.
"""

import asyncio
import copy
import json as _json
import urllib.error
import urllib.request

__all__ = ["FetchResponse", "pyfetch"]

# api.boot.dev is behind Cloudflare, which refuses the default
# Python-urllib user agent (error 1010).
USER_AGENT = "Mozilla/5.0 (X11; Linux x86_64) Lentera/1.0"


class FetchResponse:
    def __init__(self, url: str, status: int, status_text: str, headers: dict[str, str], body: bytes):
        self.url = url
        self.status = status
        self.status_text = status_text
        self.headers = headers
        self.redirected = False
        self.type = "basic"
        self._body = body

    @property
    def ok(self) -> bool:
        return 200 <= self.status < 300

    async def bytes(self) -> bytes:
        return self._body

    async def text(self) -> str:
        return self._body.decode("utf-8", errors="replace")

    async def string(self) -> str:
        return await self.text()

    async def json(self, **kwargs):
        return _json.loads(await self.text(), **kwargs)

    def clone(self) -> "FetchResponse":
        return copy.copy(self)

    def raise_for_status(self) -> None:
        if 400 <= self.status < 600:
            kind = "Client" if self.status < 500 else "Server"
            raise OSError(f"{self.status} {kind} Error: {self.status_text} for url: {self.url}")


def _fetch(url: str, options: dict) -> FetchResponse:
    headers = dict(options.get("headers") or {})
    if not any(name.lower() == "user-agent" for name in headers):
        headers["User-Agent"] = USER_AGENT
    body = options.get("body")
    if isinstance(body, str):
        body = body.encode()
    request = urllib.request.Request(url, data=body, headers=headers, method=str(options.get("method", "GET")).upper())
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return FetchResponse(response.url, response.status, response.reason, dict(response.headers), response.read())
    except urllib.error.HTTPError as error:
        return FetchResponse(url, error.code, str(error.reason), dict(error.headers), error.read())


async def pyfetch(url: str, **options) -> FetchResponse:
    return await asyncio.to_thread(_fetch, url, options)
