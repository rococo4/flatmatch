import { useEffect, useRef, useState, type ReactNode } from 'react';

import { useSwipe } from '../swipe';

type Side = 'left' | 'right';

const FAR = 100; // дальше этого карточка улетает
const FAST = 0.5; // или если смахнули быстро, пикселей в миллисекунду
const FLIGHT_MS = 180;

let nudged = false; // один раз за запуск карточка сама качнётся: подсказка, что её можно двигать

/** Карточка, которую смахивают: влево — дальше, вправо — откликнуться. */
export function SwipeCard({ onLeft, onRight, children }: { onLeft: () => void; onRight: () => void; children: ReactNode }) {
  const [gone, setGone] = useState<Side | null>(null);
  const [nudge, setNudge] = useState(() => !nudged);
  const flying = useRef(false);

  const fly = (side: Side) => {
    if (flying.current) return;
    flying.current = true;
    setGone(side);
    setTimeout(side === 'left' ? onLeft : onRight, FLIGHT_MS);
  };

  const { shift, dragging, bind } = useSwipe((x, speed) => {
    if (Math.abs(x) > FAR || Math.abs(speed) > FAST) fly(x < 0 ? 'left' : 'right');
  });

  useEffect(() => { nudged = true; }, []);

  const x = gone ? `${gone === 'left' ? '-' : ''}130%` : `${shift}px`;
  const sure = (side: Side) => (gone === side ? 1 : Math.min(1, Math.max(0, (side === 'left' ? -shift : shift) / FAR)));
  return (
    <>
      <div className={nudge && !gone ? 'swipe nudge' : 'swipe'} {...bind} onPointerDownCapture={() => setNudge(false)}
        style={{ transform: `translateX(${x}) rotate(${gone ? 0 : shift / 30}deg)`, transition: dragging ? 'none' : `transform ${FLIGHT_MS}ms ease-out` }}>
        {children}
        <span className="stamp left" style={{ opacity: sure('left') }} aria-hidden="true">Дальше</span>
        <span className="stamp right" style={{ opacity: sure('right') }} aria-hidden="true">Откликнуться</span>
      </div>
      <div className="hints spring">
        <button type="button" onClick={() => fly('left')}>← Дальше</button>
        <button type="button" className="link" onClick={() => fly('right')}>Откликнуться →</button>
      </div>
    </>
  );
}
