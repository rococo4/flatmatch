import { useRef, useState, type MouseEvent, type PointerEvent } from 'react';

const DEAD_ZONE = 8;

/**
 * Перетаскивание по горизонтали пальцем или мышью. Вертикальное движение отдаём
 * прокрутке (в стилях нужен touch-action: pan-y), а нажатие, которым кончилось
 * перетаскивание, гасим: иначе вместе со свайпом откроется то, что под пальцем.
 */
export function useSwipe(onEnd: (shift: number, speed: number) => void) {
  const [shift, setShift] = useState<number | null>(null); // null — никто не тянет
  // Всё, что решает судьбу движения, в ref: на медленном телефоне палец успевает
  // уйти раньше, чем React перерисует.
  const drag = useRef<{ id: number; x: number; y: number; at: number; moved: boolean } | null>(null);
  const swallow = useRef(false);

  const reset = () => { drag.current = null; setShift(null); };

  return {
    shift: shift ?? 0,
    dragging: shift !== null,
    bind: {
      onPointerDown: (e: PointerEvent) => {
        if (!e.isPrimary) return reset(); // второй палец: это щипок, а не свайп
        swallow.current = false;
        if (e.button === 0) drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY, at: e.timeStamp, moved: false };
      },
      onPointerMove: (e: PointerEvent) => {
        const d = drag.current;
        if (!d || e.pointerId !== d.id) return;
        if (e.pointerType === 'mouse' && !e.buttons) return reset(); // кнопку отпустили за краем
        const x = e.clientX - d.x;
        const y = e.clientY - d.y;
        if (!d.moved) {
          if (Math.abs(y) > DEAD_ZONE && Math.abs(y) > Math.abs(x)) return reset();
          if (Math.abs(x) <= DEAD_ZONE || Math.abs(x) <= Math.abs(y)) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          d.moved = swallow.current = true;
        }
        setShift(x);
      },
      onPointerUp: (e: PointerEvent) => {
        const d = drag.current;
        if (!d || e.pointerId !== d.id) return;
        reset();
        if (d.moved) onEnd(e.clientX - d.x, (e.clientX - d.x) / Math.max(1, e.timeStamp - d.at));
      },
      onPointerCancel: (e: PointerEvent) => { if (e.pointerId === drag.current?.id) reset(); },
      onClickCapture: (e: MouseEvent) => {
        if (!swallow.current) return;
        swallow.current = false;
        e.preventDefault();
        e.stopPropagation();
      },
    },
  };
}
