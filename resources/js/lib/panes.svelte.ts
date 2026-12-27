// The widths of the side columns of the code workspaces (lesson and
// practice). The learner drags them; the browser keeps them.

const storageKey = 'lentera:panes';
export const paneDefaults = { left: 340, right: 300 };
export const paneLimits = { left: [260, 640], right: [300, 640], editor: 360 } as const;

const clamp = (width: number, min: number, max: number) => Math.round(Math.max(min, Math.min(width, max)));

export class PaneWidths {
    left = $state(paneDefaults.left);
    right = $state(paneDefaults.right);
    // total is the width of the workspace, so the editor keeps its minimum.
    total = $state(0);

    load() {
        try {
            const saved = JSON.parse(localStorage.getItem(storageKey) ?? 'null');
            if (typeof saved?.left === 'number') this.left = clamp(saved.left, ...paneLimits.left);
            if (typeof saved?.right === 'number') this.right = clamp(saved.right, ...paneLimits.right);
        } catch {
            // A bad value keeps the defaults.
        }
    }

    set(side: 'left' | 'right', width: number) {
        const [min, max] = paneLimits[side];
        // The other column keeps the width that it has on this screen.
        const { left, right } = this.shown;
        const room = this.total > 0 ? this.total - (side === 'left' ? right : left) - paneLimits.editor : max;
        this.left = left;
        this.right = right;
        this[side] = clamp(width, min, Math.max(min, Math.min(max, room)));
        try {
            localStorage.setItem(storageKey, JSON.stringify({ left: this.left, right: this.right }));
        } catch {
            // Private mode: the width lasts until the page closes.
        }
    }

    reset(side: 'left' | 'right') {
        this.set(side, paneDefaults[side]);
    }

    // shown has the widths on this screen. It shrinks the saved widths on a
    // narrower screen, so the editor keeps its minimum width.
    get shown(): { left: number; right: number } {
        const { left, right } = this;
        const room = this.total - paneLimits.editor;
        if (this.total === 0 || left + right <= room) return { left, right };
        const minLeft = paneLimits.left[0];
        const shrunk = Math.max(paneLimits.right[0], Math.round((right * room) / (left + right)));
        const shownLeft = Math.max(minLeft, room - shrunk);
        return { left: shownLeft, right: Math.max(paneLimits.right[0], room - shownLeft) };
    }

    columns(middle = 'minmax(0,1fr)') {
        return `${this.shown.left}px ${middle} ${this.shown.right}px`;
    }
}
