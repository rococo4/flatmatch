import { useState } from 'react';

import { ApiError, type About, type Me } from '../api';
import { errorText } from '../format';
import { Action, Avatar, Cell, FilePick, NumberField, Screen, Section, Segments, Title } from '../ui';

interface Props {
  me: Me;
  draft: About;
  onDraft: (about: About) => void;
  onPhoto: (file: File) => Promise<void>;
  /** wantsHome — человек зовёт соседа к себе, дальше форма жилья. */
  onDone: (wantsHome: boolean) => Promise<void>;
  back?: () => void;
}

const LABELS: Record<string, string> = { photo: 'фото', gender: 'пол', age: 'возраст от 18 до 99', about: 'пара слов о себе' };

const remains = (fields: string[]) => `Осталось: ${fields.map((f) => LABELS[f] ?? f).join(', ')}`;

/** «О тебе»: и первый экран, и правка из профиля. */
export function AboutScreen({ me, draft, onDraft, onPhoto, onDone, back }: Props) {
  const [goal, setGoal] = useState<'home' | 'mate'>('home');
  const [problem, setProblem] = useState('');
  const first = !me.joined;
  const wantsHome = first && goal === 'mate';

  const missing = [
    !me.photo && 'photo',
    !draft.gender && 'gender',
    (draft.age < 18 || draft.age > 99) && 'age',
    !draft.about.trim() && 'about',
  ].filter((x) => typeof x === 'string');

  const guard = async (work: () => Promise<void>) => {
    setProblem('');
    try {
      await work();
    } catch (error) {
      setProblem(error instanceof ApiError && error.fields.length ? remains(error.fields) : errorText(error));
    }
  };
  const submit = () =>
    missing.length ? setProblem(remains(missing)) : guard(() => onDone(wantsHome));

  return (
    <Screen back={back} bar={<>
      {problem && <div className="problem" role="alert">{problem}</div>}
      <Action onClick={submit}>{!first ? 'Сохранить' : wantsHome ? 'Дальше: о жилье' : 'Показать людей'}</Action>
    </>}>
      <Title>О тебе</Title>
      {first && (
        <div>
          <div className="head">Что ищешь</div>
          <Segments label="Что ищешь" value={goal} onChange={(v) => v && setGoal(v)}
            options={[{ value: 'home', label: 'Жильё' }, { value: 'mate', label: 'Соседа к себе' }]} />
        </div>
      )}
      <Section>
        <Cell title={me.name} sub={me.photo ? 'Фото увидят другие' : 'Добавь фото, где видно лицо'} before={<Avatar src={me.photo} size={60} />}
          value={<FilePick className="link" onPick={(file) => void guard(() => onPhoto(file))}>{me.photo ? 'Изменить' : 'Добавить'}</FilePick>} />
      </Section>
      <Section>
        <div className="cell">
          <span className="main">Ты</span>
          <Segments label="Ты" width={184} value={draft.gender} onChange={(gender) => onDraft({ ...draft, gender })}
            options={[{ value: 'male', label: 'Парень' }, { value: 'female', label: 'Девушка' }]} />
        </div>
        <NumberField title="Возраст" value={draft.age || null} onChange={(age) => onDraft({ ...draft, age: age ?? 0 })} placeholder="18+" />
        <div className="cell">
          <span className="main">Сосед</span>
          <Segments label="Сосед" width={226} value={draft.mate} onChange={(mate) => mate && onDraft({ ...draft, mate })}
            options={[{ value: 'any', label: 'Любой' }, { value: 'female', label: 'Девушка' }, { value: 'male', label: 'Парень' }]} />
        </div>
      </Section>
      <Section head="Пара слов о себе" foot="Чем занимаешься и какой ты дома. Эти слова увидят другие.">
        <textarea aria-label="О себе" rows={5} maxLength={300} value={draft.about} onChange={(e) => onDraft({ ...draft, about: e.target.value })} />
      </Section>
    </Screen>
  );
}
