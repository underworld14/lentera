// formatJSONLines indents each output line that holds a JSON object, or an
// array with objects or arrays in it. A line with leading space is part of
// JSON that the program indented itself, and a list of plain values such as
// Python's [1, 2, 3] is easier to read on one line, so both stay as they
// are. The text of numbers and strings is kept, so a large id does not lose
// digits as it would through JSON.parse and stringify.
export function formatJSONLines(output: string): { text: string; changed: boolean } {
    let changed = false;
    const lines = output.split('\n').map((line) => {
        const trimmed = line.trimEnd();
        if (!/^[[{]/.test(trimmed) || !worthFormatting(trimmed)) return line;
        const indented = reindent(trimmed);
        if (indented !== trimmed) changed = true;
        return indented;
    });
    return { text: lines.join('\n'), changed };
}

function worthFormatting(text: string): boolean {
    let value: unknown;
    try {
        value = JSON.parse(text);
    } catch {
        return false;
    }
    if (!Array.isArray(value)) return value !== null && typeof value === 'object';
    return value.some((item) => item !== null && typeof item === 'object');
}

function reindent(json: string): string {
    const pad = (depth: number) => '\n' + '  '.repeat(depth);
    let out = '';
    let depth = 0;
    let inString = false;
    let escaped = false;
    for (let i = 0; i < json.length; i++) {
        const ch = json[i];
        if (inString) {
            out += ch;
            if (escaped) escaped = false;
            else if (ch === '\\') escaped = true;
            else if (ch === '"') inString = false;
            continue;
        }
        if (ch === '"') {
            inString = true;
            out += ch;
        } else if (ch === '{' || ch === '[') {
            let next = i + 1;
            while (next < json.length && /\s/.test(json[next])) next++;
            if (json[next] === (ch === '{' ? '}' : ']')) {
                out += ch + json[next];
                i = next;
            } else {
                depth++;
                out += ch + pad(depth);
            }
        } else if (ch === '}' || ch === ']') {
            depth--;
            out += pad(depth) + ch;
        } else if (ch === ',') {
            out += ',' + pad(depth);
        } else if (ch === ':') {
            out += ': ';
        } else if (!/\s/.test(ch)) {
            out += ch;
        }
    }
    return out;
}
