import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

import type { Photo } from './api';
import { insideTelegram, onBack } from './telegram';

/* Иконки */

const stroke = { fill: 'none', stroke: 'currentColor', strokeLinecap: 'round', strokeLinejoin: 'round' } as const;

export const Chevron = () => (
  <svg width="8" height="14" viewBox="0 0 8 14" aria-hidden="true"><path d="M1 1 L7 7 L1 13" {...stroke} strokeWidth="2" /></svg>
);
export const Plus = ({ size = 14 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true"><path d="M8 1.5 V14.5 M1.5 8 H14.5" {...stroke} strokeWidth="2.6" /></svg>
);
export const Pencil = () => (
  <svg width="20" height="20" viewBox="0 0 20 20" aria-hidden="true">
    <path d="M3 17 L3.8 13.2 L13.6 3.4 C14.2 2.8 15.1 2.8 15.7 3.4 L16.6 4.3 C17.2 4.9 17.2 5.8 16.6 6.4 L6.8 16.2 Z M12 5 L15 8" {...stroke} strokeWidth="1.8" />
  </svg>
);
export const FilterIcon = () => (
  <svg width="18" height="14" viewBox="0 0 18 14" aria-hidden="true"><path d="M1 2 H17 M4 7 H14 M7 12 H11" {...stroke} strokeWidth="2" /></svg>
);
export const ShareIcon = () => (
  <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><path d="M9 11.5 V2 M5.5 5 L9 1.5 L12.5 5 M4 8.5 H3 V16 H15 V8.5 H14" {...stroke} strokeWidth="1.8" /></svg>
);
export const ClockIcon = () => (
  <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true"><circle cx="7" cy="7" r="6" {...stroke} strokeWidth="1.6" /><path d="M7 3.6 V7 L9.4 8.6" {...stroke} strokeWidth="1.6" /></svg>
);
const Cross = () => (
  <svg width="22" height="22" viewBox="0 0 12 12" aria-hidden="true"><path d="M2 2 L10 10 M10 2 L2 10" {...stroke} strokeWidth="2" /></svg>
);
const HouseIcon = () => (
  <svg width="30" height="30" viewBox="0 0 30 30" aria-hidden="true" className="link"><path d="M5 14 L15 5 L25 14 V25 H5 Z M12 25 V18 H18 V25" {...stroke} strokeWidth="2" /></svg>
);

/* Раскладка */

/** Экран поверх вкладок. onBack подключает стрелку «Назад» Telegram. */
export function Screen({ back, bar, children }: { back?: () => void; bar?: ReactNode; children: ReactNode }) {
  // Подписываемся один раз: стрелка не должна мигать при каждой перерисовке.
  const latest = useRef(back);
  useEffect(() => { latest.current = back; });
  const hasBack = back !== undefined;
  useEffect(() => (hasBack ? onBack(() => latest.current?.()) : undefined), [hasBack]);
  return (
    <div className="screen">
      <DevNav back={back} />
      <div className="body">{children}</div>
      {bar && <div className="bar">{bar}</div>}
    </div>
  );
}

export function DevNav({ back }: { back?: () => void }) {
  if (insideTelegram) return null;
  return (
    <div className="devnav">
      {back ? <button type="button" className="link" style={{ textAlign: 'left' }} onClick={back}>Назад</button> : <span />}
      <b>Flat Match</b>
    </div>
  );
}

export function Title({ children, sub }: { children: ReactNode; sub?: ReactNode }) {
  return <div className="title"><h1>{children}</h1>{sub && <p>{sub}</p>}</div>;
}

export function Section({ head, foot, wrong, children }: { head?: ReactNode; foot?: ReactNode; wrong?: boolean; children: ReactNode }) {
  return (
    <section className={wrong ? 'wrong' : undefined}>
      {head && <div className="head">{head}</div>}
      <div className="card">{children}</div>
      {foot && <div className="foot">{foot}</div>}
    </section>
  );
}

interface CellProps {
  title: ReactNode;
  sub?: ReactNode;
  before?: ReactNode;
  value?: ReactNode;
  wrong?: boolean;
  onClick?: () => void;
}

/** Строка раздела. С onClick превращается в кнопку со стрелкой. */
export function Cell({ title, sub, before, value, wrong, onClick }: CellProps) {
  const look = wrong ? 'cell wrong' : 'cell';
  const content = (
    <>
      {before}
      <div className="main">{title}{sub && <div className="sub">{sub}</div>}</div>
      {(value || onClick) && <div className="value">{value}{onClick && <Chevron />}</div>}
    </>
  );
  return onClick ? <button type="button" className={look} onClick={onClick}>{content}</button> : <div className={look}>{content}</div>;
}

/* Поля */

interface FieldProps {
  title: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  type?: 'text' | 'date';
  maxLength?: number;
  wrong?: boolean;
}

export function Field({ title, value, onChange, placeholder, type = 'text', maxLength, wrong }: FieldProps) {
  return (
    <label className={wrong ? 'cell wrong' : 'cell'}>
      <span className="main" style={{ flex: 'none' }}>{title}</span>
      <input type={type} value={value} placeholder={placeholder} maxLength={maxLength} aria-invalid={wrong} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}

const digits = (text: string) => text.replace(/\D/g, '').slice(0, 7);

/** Целое число или пусто. Деньги показывает тройками: «32 000». */
export function NumberField({ value, onChange, money, ...rest }: Omit<FieldProps, 'value' | 'onChange' | 'type'> & {
  value: number | null;
  onChange: (value: number | null) => void;
  money?: boolean;
}) {
  const raw = value === null ? '' : String(value);
  const text = money ? raw.replace(/\B(?=(\d{3})+$)/g, '\u00a0') : raw;
  return (
    <label className={rest.wrong ? 'cell wrong' : 'cell'}>
      <span className="main" style={{ flex: 'none' }}>{rest.title}</span>
      <input inputMode="numeric" value={text} placeholder={rest.placeholder} aria-invalid={rest.wrong}
        onChange={(e) => { const next = digits(e.target.value); onChange(next === '' ? null : Number(next)); }} />
    </label>
  );
}

export interface Option<T extends string> { value: T; label: string }

/** Выбор одного из нескольких. clearable позволяет снять ответ повторным нажатием. */
export function Segments<T extends string>({ label, options, value, onChange, width, clearable, uneven }: {
  label: string;
  options: Option<T>[];
  value: T | '';
  onChange: (value: T | '') => void;
  width?: number;
  clearable?: boolean;
  /** Ширина по тексту, а не поровну: когда одна из подписей длинная. */
  uneven?: boolean;
}) {
  return (
    <div className={uneven ? 'segments uneven' : 'segments'} role="group" aria-label={label} style={{ width }}>
      {options.map((o) => (
        <button key={o.value} type="button" aria-pressed={o.value === value}
          onClick={() => onChange(clearable && o.value === value ? '' : o.value)}>{o.label}</button>
      ))}
    </div>
  );
}

export function Toggle({ title, on, onChange, look }: { title: string; on: boolean; onChange: (on: boolean) => void; look: 'switch' | 'check' }) {
  const mark = look === 'switch'
    ? <span className="switch" />
    : <span className="check"><svg viewBox="0 0 18 18" aria-hidden="true" style={{ display: 'block' }}><path d="M4 9.5 L7.7 13 L14 5.5" {...stroke} strokeWidth="2.2" /></svg></span>;
  return (
    <button type="button" className="cell" aria-pressed={on} onClick={() => onChange(!on)}>
      {look === 'check' && mark}
      <span className="main">{title}</span>
      {look === 'switch' && mark}
    </button>
  );
}

/** Кнопка выбора файла. Рисуется детьми, сам input не виден, но доступен с клавиатуры. */
export function FilePick({ onPick, className, children }: { onPick: (file: File) => void; className?: string; children: ReactNode }) {
  const id = useId();
  return (
    <label htmlFor={id} className={className} style={{ cursor: 'pointer' }}>
      {children}
      <input id={id} type="file" accept="image/*" style={{ position: 'absolute', width: 1, height: 1, opacity: 0 }}
        onChange={(e) => { const file = e.target.files?.[0]; e.target.value = ''; if (file) onPick(file); }} />
    </label>
  );
}

export function PhotoGrid({ photos, loading, max, onAdd, onRemove }: { photos: Photo[]; loading: number; max: number; onAdd: (file: File) => void; onRemove: (key: string) => void }) {
  return (
    <div className="photos">
      {photos.map((p) => (
        <div key={p.key}>
          <img src={p.url} alt="Фото жилья" />
          <button type="button" className="remove" aria-label="Убрать фото" onClick={() => onRemove(p.key)}><Cross /></button>
        </div>
      ))}
      {Array.from({ length: loading }, (_, i) => <div key={i} className="loading" aria-label="Фото загружается" />)}
      {photos.length + loading < max && <FilePick className="add" onPick={onAdd}>{photos.length ? 'Ещё фото' : 'Фото'}</FilePick>}
    </div>
  );
}

/* Мелочи */

export const Avatar = ({ src, size }: { src: string; size: number }) =>
  src ? <img className="avatar" src={src} alt="" width={size} height={size} /> : <div className="avatar" style={{ width: size, height: size }} />;

export const Thumb = ({ src }: { src?: string }) => (src ? <img className="thumb" src={src} alt="" /> : <div className="thumb"><HouseIcon /></div>);

export function Empty({ title, children, action, picture }: { title: string; children?: ReactNode; action?: ReactNode; picture?: boolean }) {
  return <div className="empty">{picture && <img src="/night.svg" alt="" width={240} height={172} />}<div><h1>{title}</h1>{children && <p>{children}</p>}</div>{action}</div>;
}

/** Два столбца ответов, расхождения подсвечены. */
export function Compare({ me, them, rows }: { me: string; them: string; rows: { title: string; mine: string; theirs: string; differs: boolean }[] }) {
  return (
    <table className="compare">
      <thead><tr><th scope="col" aria-label="Вопрос" /><th scope="col">{me}</th><th scope="col">{them}</th></tr></thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.title} className={r.differs ? 'differs' : undefined}><th scope="row">{r.title}</th><td>{r.mine}</td><td>{r.theirs}</td></tr>
        ))}
      </tbody>
    </table>
  );
}

/** Окно снизу. Закрывается фоном, стрелкой «Назад» в Telegram и клавишей Esc. */
export function Sheet({ label, onClose, children }: { label: string; onClose: () => void; children: ReactNode }) {
  const panel = useRef<HTMLDivElement>(null);
  const latest = useRef(onClose);
  useEffect(() => { latest.current = onClose; });
  useEffect(() => {
    const before = document.activeElement;
    const off = onBack(() => latest.current());
    const press = (e: KeyboardEvent) => { if (e.key === 'Escape') latest.current(); };
    window.addEventListener('keydown', press);
    panel.current?.focus();
    return () => {
      off();
      window.removeEventListener('keydown', press);
      if (before instanceof HTMLElement) before.focus();
    };
  }, []);
  return createPortal(
    <div className="sheet" onClick={onClose}>
      <div ref={panel} role="dialog" aria-modal="true" aria-label={label} tabIndex={-1} onClick={(e) => e.stopPropagation()}>{children}</div>
    </div>,
    document.body,
  );
}

export function Toast({ text, onDone }: { text: string; onDone: () => void }) {
  useEffect(() => {
    const timer = setTimeout(onDone, 2500);
    return () => clearTimeout(timer);
  }, [text, onDone]);
  return <div className="toast" role="status">{text}</div>;
}

/** Кнопка, которая ждёт своё действие и не даёт нажать себя дважды. */
export function Action({ children, onClick, kind }: { children: ReactNode; onClick: () => unknown; kind?: 'second' }) {
  const [busy, setBusy] = useState(false);
  return (
    <button type="button" className={kind ? `button ${kind}` : 'button'} disabled={busy}
      onClick={async () => {
        setBusy(true);
        try {
          await onClick();
        } finally {
          setBusy(false);
        }
      }}>
      {children}
    </button>
  );
}
