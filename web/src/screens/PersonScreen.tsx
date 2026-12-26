import type { Card } from '../api';
import { Action, ClockIcon, Screen, Section } from '../ui';
import { PersonCard } from './PersonCard';

interface Props {
  card: Card;
  onHome: () => void;
  onRespond: () => void;
  onAccept: () => Promise<void>;
  onDecline: () => Promise<void>;
  onWithdraw: () => Promise<void>;
  back: () => void;
}

/** Человек, открытый не из ленты: из откликов, после мэтча или по кнопке бота. */
export function PersonScreen({ card, onHome, onRespond, onAccept, onDecline, onWithdraw, back }: Props) {
  const { person, state, message } = card;
  const bar = {
    none: <Action onClick={onRespond}>Откликнуться</Action>,
    incoming: <div className="pair"><Action kind="second" onClick={onDecline}>Не подходит</Action><Action onClick={onAccept}>Познакомиться</Action></div>,
    waiting: <Action kind="second" onClick={onWithdraw}>Удалить отклик</Action>,
    match: undefined,
  }[state];
  const head = { none: '', incoming: `${person.name} хочет познакомиться`, waiting: 'Твой отклик', match: '' }[state];
  return (
    <Screen back={back} bar={bar}>
      {state === 'waiting' && <div className="wait wide"><ClockIcon />Ждём, что ответит {person.name}</div>}
      {head && (message || state !== 'waiting') && (message
        ? <Section head={head}><div style={{ padding: '12px 16px', overflowWrap: 'anywhere', whiteSpace: 'pre-line' }}>{message}</div></Section>
        : <div className="head" style={{ paddingBottom: 0 }}>{head}</div>)}
      <PersonCard person={person} onHome={onHome} />
    </Screen>
  );
}
