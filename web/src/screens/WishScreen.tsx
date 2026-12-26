import { useState } from 'react';

import type { Wish } from '../api';
import { errorText, tidy } from '../format';
import { Action, Screen, Title } from '../ui';
import { WishFields } from './WishFields';

/** Какое жильё человек ищет: это видно в его карточке. Ленту не сужает, только ставит подходящее жильё первым. */
export function WishScreen({ wish, onSave, back }: { wish: Wish; onSave: (wish: Wish) => Promise<void>; back: () => void }) {
  const [draft, setDraft] = useState(wish);
  const [problem, setProblem] = useState('');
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
      <Action onClick={save}>Сохранить</Action>
    </>}>
      <Title sub="Это увидят в твоей карточке">Что ищешь</Title>
      <WishFields value={draft} onChange={(patch) => setDraft((d) => ({ ...d, ...patch }))} anywhere="Не выбрано, подойдёт вся Москва" />
    </Screen>
  );
}
