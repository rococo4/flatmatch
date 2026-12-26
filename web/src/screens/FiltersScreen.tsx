import { useState } from 'react';

import type { LookFor, Search } from '../api';
import { errorText, NO_FILTERS } from '../format';
import { Action, NumberField, Screen, Section, Title, Toggle } from '../ui';

const OKRUGS = ['ЦАО', 'САО', 'СВАО', 'ВАО', 'ЮВАО', 'ЮАО', 'ЮЗАО', 'ЗАО', 'СЗАО', 'ЗелАО', 'НАО', 'ТАО'];

export function FiltersScreen({ search, onSave, back }: { search: Search; onSave: (search: Search) => Promise<void>; back: () => void }) {
  const [draft, setDraft] = useState(search);
  const [problem, setProblem] = useState('');
  const set = (patch: Partial<Search>) => setDraft((d) => ({ ...d, ...patch }));

  // Две галочки складываются в одно значение; снять обе нельзя — показывать было бы некого.
  const homes = draft.look_for !== 'people';
  const people = draft.look_for !== 'home';
  const look = (h: boolean, p: boolean): LookFor => (h === p ? 'all' : h ? 'home' : 'people');

  const save = async () => {
    // Перепутал местами — поменяем за него.
    const { price_min: min, price_max: max } = draft;
    const swapped = min !== null && max !== null && min > max;
    setProblem('');
    try {
      await onSave({ ...draft, price_min: (swapped ? max : min) || null, price_max: (swapped ? min : max) || null });
    } catch (error) {
      setProblem(errorText(error));
    }
  };

  return (
    <Screen back={back} bar={<>
      {problem && <div className="problem" role="alert">{problem}</div>}
      <div className="pair">
        <button type="button" className="button second" onClick={() => setDraft(NO_FILTERS)}>Сбросить</button>
        <Action onClick={save}>Показать</Action>
      </div>
    </>}>
      <Title sub="Всё по желанию. Округ и цену покажем и в твоей карточке">Фильтры</Title>
      <Section head="Кого показывать">
        <Toggle look="check" title="Есть жильё" on={homes} onChange={(on) => set({ look_for: look(on, on ? people : true) })} />
        <Toggle look="check" title="Ищут жильё" on={people} onChange={(on) => set({ look_for: look(on ? homes : true, on) })} />
      </Section>
      <Section head="Округ" foot={draft.okrugs.length ? `Ищем: ${draft.okrugs.join(', ')}` : 'Не выбрано, ищем по всей Москве'}>
        <div className="chips">
          {OKRUGS.map((o) => {
            const on = draft.okrugs.includes(o);
            return (
              <button key={o} type="button" aria-pressed={on}
                onClick={() => set({ okrugs: OKRUGS.filter((x) => (x === o ? !on : draft.okrugs.includes(x))) })}>{o}</button>
            );
          })}
        </div>
      </Section>
      <Section head="Цена в месяц, ₽" foot="С человека, вместе со счетами">
        <div className="range">
          <NumberField title="От" money value={draft.price_min} onChange={(price_min) => set({ price_min })} placeholder="любая" />
          <NumberField title="До" money value={draft.price_max} onChange={(price_max) => set({ price_max })} placeholder="любая" />
        </div>
      </Section>
    </Screen>
  );
}
