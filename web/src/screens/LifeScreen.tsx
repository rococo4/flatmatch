import { useState } from 'react';

import type { Life } from '../api';
import { errorText, plural, QUESTIONS, unanswered } from '../format';
import { Action, Screen, Segments, Title } from '../ui';

interface Props {
  life: Life;
  /** Спросить только то, на что ещё нет ответа. */
  onlyMissing?: boolean;
  done: string;
  onSave: (life: Life) => Promise<void>;
  onSkip?: () => void;
  back: () => void;
}

const COUNT = ['', 'один', 'два', 'три', 'четыре', 'пять'];

/** Пять вопросов про быт. Все по желанию. */
export function LifeScreen({ life, onlyMissing, done, onSave, onSkip, back }: Props) {
  const [draft, setDraft] = useState(life);
  const [asked] = useState(() => (onlyMissing ? unanswered(life) : QUESTIONS));
  const [problem, setProblem] = useState('');
  const partly = asked.length < QUESTIONS.length;

  const save = async () => {
    setProblem('');
    try {
      await onSave(draft);
    } catch (error) {
      setProblem(errorText(error));
    }
  };

  return (
    <Screen back={back} bar={<>
      {problem && <div className="problem" role="alert">{problem}</div>}
      {onSkip
        ? <div className="pair"><button type="button" className="button second" onClick={onSkip}>Пропустить</button><Action onClick={save}>{done}</Action></div>
        : <Action onClick={save}>{done}</Action>}
    </>}>
      {partly
        ? <Title sub="Остальное уже заполнено">{plural(asked.length, 'Остался', 'Осталось', 'Осталось')} {COUNT[asked.length]} {plural(asked.length, 'вопрос', 'вопроса', 'вопросов')}</Title>
        : <Title sub="По желанию. Ответы увидят только те, с кем будет мэтч.">Как живёшь дома?</Title>}
      {asked.map((q) => (
        <div key={q.key}>
          <div className="head">{q.title}</div>
          <Segments label={q.title} clearable uneven={q.key === 'expenses'} value={draft[q.key]} options={q.options} onChange={(v) => setDraft((d) => ({ ...d, [q.key]: v }))} />
        </div>
      ))}
    </Screen>
  );
}
