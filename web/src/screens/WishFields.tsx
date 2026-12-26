import type { Wish } from '../api';
import { NumberField, Section } from '../ui';

const OKRUGS = ['ЦАО', 'САО', 'СВАО', 'ВАО', 'ЮВАО', 'ЮАО', 'ЮЗАО', 'ЗАО', 'СЗАО', 'ЗелАО', 'НАО', 'ТАО'];

/** Округ и цена: одни и те же поля в фильтрах ленты и в «Что ищешь» профиля. */
export function WishFields({ value, onChange, anywhere }: { value: Wish; onChange: (patch: Partial<Wish>) => void; anywhere: string }) {
  return (
    <>
      <Section head="Округ" foot={value.okrugs.length ? `Выбрано: ${value.okrugs.join(', ')}` : anywhere}>
        <div className="chips">
          {OKRUGS.map((o) => {
            const on = value.okrugs.includes(o);
            return (
              <button key={o} type="button" aria-pressed={on}
                onClick={() => onChange({ okrugs: OKRUGS.filter((x) => (x === o ? !on : value.okrugs.includes(x))) })}>{o}</button>
            );
          })}
        </div>
      </Section>
      <Section head="Цена в месяц, ₽" foot="С человека, вместе со счетами">
        <div className="range">
          <NumberField title="От" money value={value.price_min} onChange={(price_min) => onChange({ price_min })} placeholder="любая" />
          <NumberField title="До" money value={value.price_max} onChange={(price_max) => onChange({ price_max })} placeholder="любая" />
        </div>
      </Section>
    </>
  );
}
