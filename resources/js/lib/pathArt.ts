// Each career path has a lantern character dressed for its job, on a fixed night band.
// The band colors do not change with the theme.
export type PathRole = 'backend' | 'api' | 'devops' | 'data' | 'lantern';

export interface Band {
    bg: string;
    line: string;
}

const roleBands: Record<Exclude<PathRole, 'lantern'>, Band> = {
    backend: { bg: '#10302F', line: '#5CC8D4' },
    api: { bg: '#172338', line: '#8DB8F2' },
    devops: { bg: '#34191F', line: '#F29AB0' },
    data: { bg: '#261E36', line: '#C4A8F0' },
};

const spare = Object.values(roleBands);

// Path ids come from the course catalog. A path with no known job gets the plain lantern.
export function pathRole(id: string): PathRole {
    if (id.includes('devops')) return 'devops';
    if (id.includes('data')) return 'data';
    if (id.includes('typescript')) return 'api';
    if (id.includes('backend')) return 'backend';
    return 'lantern';
}

export function pathBand(id: string, index = 0): Band {
    const role = pathRole(id);
    return role === 'lantern' ? spare[index % spare.length] : roleBands[role];
}
