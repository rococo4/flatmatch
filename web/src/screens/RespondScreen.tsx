import { useState } from 'react';

import type { Me, Person } from '../api';
import { errorText } from '../format';
import { Action, Avatar, Cell, Screen, Section, Title } from '../ui';

export function RespondScreen({ me, person, onSend, back }: { me: Me; person: Person; onSend: (message: string) => Promise<void>; back: () => void }) {
  const [message, setMessage] = useState('');
  const [problem, setProblem] = useState('');
  const send = async () => {
    setProblem('');
    try {
      await onSend(message);
    } catch (error) {
      setProblem(errorText(error));
    }
  };
  return (
    <Screen back={back} bar={<>
      {problem && <div className="problem" role="alert">{problem}</div>}
      <Action onClick={send}>Отправить</Action>
    </>}>
      <Title>Отклик {person.name_dat}</Title>
      <Section head={`Так тебя увидит ${person.name}`}>
        <Cell title={`${me.name}, ${me.age}`} sub={me.about} before={<Avatar src={me.photo} size={60} />} />
      </Section>
      <Section head="Сообщение, по желанию">
        <textarea aria-label={`Сообщение ${person.name_dat}`} rows={4} maxLength={500} placeholder="Можно не писать" value={message} onChange={(e) => setMessage(e.target.value)} />
      </Section>
    </Screen>
  );
}
