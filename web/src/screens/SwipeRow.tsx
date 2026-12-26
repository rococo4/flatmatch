import type { ReactNode } from 'react';

import { useSwipe } from '../swipe';

const WIDTH = 116;

/** Строка списка: смахнул влево — справа открылась красная кнопка. */
export function SwipeRow({ open, onOpen, action, onAction, children }: {
  open: boolean;
  onOpen: (open: boolean) => void;
  action: string;
  onAction: () => void;
  children: ReactNode;
}) {
  const rest = open ? -WIDTH : 0;
  const { shift, dragging, bind } = useSwipe((x) => onOpen(rest + x < -WIDTH / 2));
  const x = Math.min(0, Math.max(-WIDTH * 1.3, rest + shift));
  return (
    <div className="swiperow">
      <button type="button" className="away" style={{ width: WIDTH, visibility: x ? 'visible' : 'hidden' }} tabIndex={open ? 0 : -1} aria-hidden={!open} onClick={onAction}>{action}</button>
      <div className="cell" {...bind} style={{ transform: `translateX(${x}px)`, transition: dragging ? 'none' : 'transform 160ms ease-out' }}
        onClickCapture={(e) => {
          bind.onClickCapture(e);
          if (!open || e.isPropagationStopped()) return;
          e.stopPropagation(); // нажатие на сдвинутую строку возвращает её на место
          onOpen(false);
        }}>
        {children}
      </div>
    </div>
  );
}
