import { useState } from 'react';

import type { Filters, LookFor } from '../api';
import { errorText, NO_FILTERS, tidy } from '../format';
import { Action, Screen, Section, Title, Toggle } from '../ui';
import { WishFields } from './WishFields';

/** Кого показывать в ленте. Карточку самого человека не меняет. */
export function FiltersScreen({ filters, onSave, back }: { filters: Filters; onSave: (filters: Filters) => Promise<void>; back: () => void }) {
  const [draft, setDraft] = useState(filters);
  const [problem, setProblem] = useState('');
  const set = (patch: Partial<Filters>) => setDraft((d) => ({ ...d, ...patch }));

  // Две галочки складываются в одно значение; снять обе нельзя — показывать было бы некого.
  const homes = draft.look_for !== 'people';
  const people = draft.look_for !== 'home';
  const look = (h: boolean, p: boolean): LookFor => (h === p ? 'all' : h ? 'home' : 'people');

  const save = async () => {
    setProblem('');
    try {
      await onSave(tidy(draft));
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
      <Title>Фильтры</Title>
      <Section head="Кого показывать">
        <Toggle look="check" title="Есть жильё" on={homes} onChange={(on) => set({ look_for: look(on, on ? people : true) })} />
        <Toggle look="check" title="Ищут жильё" on={people} onChange={(on) => set({ look_for: look(on ? homes : true, on) })} />
      </Section>
      <WishFields value={draft} onChange={set} anywhere="Не выбрано, показываем всю Москву" />
    </Screen>
  );
}
