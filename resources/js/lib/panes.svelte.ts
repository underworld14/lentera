// The widths of the side columns of the code workspaces (lesson and
// practice). The learner drags them; the browser keeps them.

const storageKey = 'lentera:panes';
export const paneDefaults = { left: 340, right: 300 };
export const paneLimits = { left: [260, 640], right: [240, 640], editor: 360 } as const;

export class PaneWidths {
    left = $state(paneDefaults.left);
    right = $state(paneDefaults.right);
    // total is the width of the workspace, so the editor keeps its minimum.
    total = $state(0);

    load() {
        try {
            const saved = JSON.parse(localStorage.getItem(storageKey) ?? 'null');
            if (typeof saved?.left === 'number') this.left = saved.left;
            if (typeof saved?.right === 'number') this.right = saved.right;
        } catch {
            // A bad value keeps the defaults.
        }
    }

    set(side: 'left' | 'right', width: number) {
        const [min, max] = paneLimits[side];
        const other = side === 'left' ? this.right : this.left;
        const room = this.total > 0 ? this.total - other - paneLimits.editor : max;
        this[side] = Math.round(Math.max(min, Math.min(width, max, room)));
        try {
            localStorage.setItem(storageKey, JSON.stringify({ left: this.left, right: this.right }));
        } catch {
            // Private mode: the width lasts until the page closes.
        }
    }

    reset(side: 'left' | 'right') {
        this.set(side, paneDefaults[side]);
    }

    // columns shrinks saved widths on a narrower screen, so the editor keeps
    // its minimum width.
    columns(middle = 'minmax(0,1fr)') {
        let { left, right } = this;
        const room = this.total - paneLimits.editor;
        if (this.total > 0 && left + right > room) {
            const scale = room / (left + right);
            left = Math.max(paneLimits.left[0], Math.round(left * scale));
            right = Math.max(paneLimits.right[0], Math.round(right * scale));
        }
        return `${left}px ${middle} ${right}px`;
    }
}
