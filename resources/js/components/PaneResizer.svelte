<script lang="ts">
    import { type PaneWidths, paneLimits } from '@/lib/panes.svelte';

    // A drag handle on the border of a side column. It shows only on wide
    // screens, where the columns sit side by side.
    let { panes, side, label }: { panes: PaneWidths; side: 'left' | 'right'; label: string } = $props();

    let start = { x: 0, width: 0 };
    let dragging = $state(false);

    function down(event: PointerEvent) {
        if (event.button !== 0) return;
        (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
        start = { x: event.clientX, width: panes.shown[side] };
        dragging = true;
    }

    function move(event: PointerEvent) {
        if (!dragging) return;
        const delta = event.clientX - start.x;
        panes.set(side, start.width + (side === 'left' ? delta : -delta));
    }

    function key(event: KeyboardEvent) {
        const step = event.shiftKey ? 64 : 16;
        const grow = side === 'left' ? 'ArrowRight' : 'ArrowLeft';
        const shrink = side === 'left' ? 'ArrowLeft' : 'ArrowRight';
        if (event.key === grow) panes.set(side, panes.shown[side] + step);
        else if (event.key === shrink) panes.set(side, panes.shown[side] - step);
        else if (event.key === 'Home') panes.reset(side);
        else return;
        event.preventDefault();
    }
</script>

<!-- A focusable separator with a value is the WAI-ARIA window splitter pattern. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
    role="separator"
    aria-orientation="vertical"
    aria-label={label}
    aria-valuenow={panes.shown[side]}
    aria-valuemin={paneLimits[side][0]}
    aria-valuemax={paneLimits[side][1]}
    tabindex="0"
    title="Drag to resize. Double-click to reset."
    class="group absolute inset-y-0 z-20 hidden w-2 -translate-x-1/2 cursor-col-resize touch-none outline-none lg:block"
    style:left={side === 'left' ? `${panes.shown.left}px` : `calc(100% - ${panes.shown.right}px)`}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={() => (dragging = false)}
    onpointercancel={() => (dragging = false)}
    ondblclick={() => panes.reset(side)}
    onkeydown={key}
>
    <span
        class="absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2 transition-colors group-hover:bg-ring/60 group-focus-visible:bg-ring"
        class:bg-ring={dragging}
    ></span>
</div>
