import { useEffect, useState, type ReactNode } from 'react';

import type { Card, Me, Person } from '../api';
import { ago, hasFilters, homeCost, homeTitle, nameAge, priceRange, QUESTIONS, status, summary, unanswered } from '../format';
import { openChat } from '../telegram';
import { Action, Avatar, Cell, Chevron, ClockIcon, Empty, FilterIcon, Pencil, Plus, Section, Thumb, Title, Toggle } from '../ui';
import { PersonCard } from './PersonCard';
import { Share } from './Share';
import { SwipeCard } from './SwipeCard';
import { SwipeRow } from './SwipeRow';

/* Люди */

interface FeedProps {
  me: Me;
  person: Person | undefined;
  /** Следующий: его фото грузим заранее, чтобы после свайпа не мигал серый квадрат. */
  after: Person | undefined;
  onAddHome: () => void;
  onFilters: () => void;
  onNext: () => void;
  /** Есть, когда лента кончилась, а пролистанных можно вернуть. */
  onAgain?: () => Promise<void>;
  onRespond: () => void;
  onHome: () => void;
  onCopied: () => void;
}

export function FeedTab({ me, person, after, onCopied, onAddHome, onFilters, onNext, onAgain, onRespond, onHome }: FeedProps) {
  useEffect(() => { if (after) new Image().src = after.photo; }, [after]);
  if (!person) {
    const narrow = hasFilters(me.filters);
    return (
      <Empty title="Пока всё" picture action={
        <div className="stack">
          {onAgain && <Action onClick={onAgain}>Показать ещё раз</Action>}
          {narrow && <button type="button" className="button second" onClick={onFilters}>Изменить фильтры</button>}
          {me.shown && <Share me={me} onCopied={onCopied} />}
        </div>
      }>{narrow ? 'Под твои фильтры больше никого нет.' : 'Новых людей пока нет. Загляни позже.'}</Empty>
    );
  }
  return (
    <div className="feed">
      <div className="top">
        {me.home ? <span /> : <button type="button" className="button small call" onClick={onAddHome}><Plus />Добавить жильё</button>}
        <button type="button" className="button small second" onClick={onFilters}><FilterIcon />Фильтры</button>
      </div>
      <SwipeCard key={person.id} onLeft={onNext} onRight={onRespond}><PersonCard person={person} onHome={onHome} /></SwipeCard>
    </div>
  );
}

/* Отклики */

interface RepliesProps {
  cards: Card[];
  onOpen: (card: Card) => void;
  /** Удалить мэтч, забрать свой отклик или отказать — смотря что между вами. */
  onRemove: (card: Card) => void;
}

const REMOVE = { none: '', incoming: 'Не подходит', waiting: 'Удалить', match: 'Удалить' };

export function RepliesTab({ cards, onOpen, onRemove }: RepliesProps) {
  const [opened, setOpened] = useState(''); // у кого сейчас открыта красная кнопка
  if (!cards.length) return <Empty title="Пока пусто">Здесь будут отклики и мэтчи. Откликнись на кого-нибудь первым.</Empty>;
  const group = (state: Card['state'], head: string, side?: (card: Card) => ReactNode) => {
    const list = cards.filter((c) => c.state === state);
    return list.length > 0 && (
      <Section head={head}>
        {list.map((card) => {
          const { person } = card;
          return (
            <SwipeRow key={person.id} open={opened === person.id} onOpen={(open) => setOpened(open ? person.id : '')}
              action={REMOVE[state]} onAction={() => { setOpened(''); onRemove(card); }}>
              <button type="button" className="cell" onClick={() => onOpen(card)}>
                <Avatar src={person.photo} size={52} />
                <span className="main">
                  {nameAge(person)}<span className="sub">{summary(person)}</span>
                  {state === 'waiting' && <Waiting at={card.at} />}
                </span>
              </button>
              {side?.(card)}
            </SwipeRow>
          );
        })}
      </Section>
    );
  };
  return (
    <div className="body">
      <Title>Отклики</Title>
      {group('incoming', 'Хотят познакомиться', () => <span className="value"><Chevron /></span>)}
      {group('match', 'Мэтчи', (card) => card.username && (
        <button type="button" className="link" style={{ minHeight: 46, padding: '0 16px' }} onClick={() => openChat(card.username)}>Написать</button>
      ))}
      {group('waiting', 'Твои отклики')}
    </div>
  );
}

function Waiting({ at }: { at: string | null }) {
  const time = at ? ago(at) : 'сейчас';
  return <span className="wait"><ClockIcon />Ждём ответа{time !== 'сейчас' && `, ${time}`}</span>;
}

/* Профиль */

interface ProfileProps {
  me: Me;
  onAbout: () => void;
  onWish: () => void;
  onLife: () => void;
  onHome: () => void;
  onShown: (shown: boolean) => void;
  onCopied: () => void;
}

export function ProfileTab({ me, onAbout, onWish, onLife, onHome, onShown, onCopied }: ProfileProps) {
  const answered = QUESTIONS.length - unanswered(me.life).length;
  return (
    <div className="body">
      <div className="center" style={{ gap: 12, padding: '10px 16px 0' }}>
        <Avatar src={me.photo} size={76} />
        <div>
          <h1><span style={{ position: 'relative' }}>{me.name}, {me.age}<button type="button" className="edit" aria-label="Изменить «О тебе»" onClick={onAbout}><Pencil /></button></span></h1>
          <div className="pill">{status(me.home)}</div>
          <p style={{ marginTop: 8, color: 'var(--hint)', textWrap: 'balance', overflowWrap: 'anywhere' }}>{me.about}</p>
        </div>
      </div>
      {me.shown && <div className="center"><Share me={me} small onCopied={onCopied} /></div>}
      {!me.home && (
        <Section head="Что ищешь">
          <Cell title="Округ" value={me.wish.okrugs.join(', ') || 'вся Москва'} onClick={onWish} />
          <Cell title="Цена" value={priceRange(me.wish.price_min, me.wish.price_max) || 'любая'} onClick={onWish} />
        </Section>
      )}
      <Section foot="Видны только после мэтча">
        <Cell title="Ответы про быт" onClick={onLife}
          value={answered === 0 ? 'не заполнены' : answered === QUESTIONS.length ? 'заполнены' : `${answered} из ${QUESTIONS.length}`} />
      </Section>
      {me.home ? (
        <Section>
          <Cell title={homeTitle(me.home)} sub={<>{me.home.station}<br />{homeCost(me.home)}</>} before={<Thumb src={me.home.photos[0]?.url} />} onClick={onHome} />
        </Section>
      ) : (
        <Section foot="Статус сменится на «Есть жильё»">
          <button type="button" className="cell link" onClick={onHome}>
            <span style={{ display: 'flex', padding: 7, borderRadius: 7, background: 'var(--button)', color: 'var(--button-text)' }}><Plus /></span>
            <span className="main">Добавить жильё</span>
          </button>
        </Section>
      )}
      <Section foot={me.shown ? 'Выключи, когда найдёшь соседа' : 'Сейчас тебя нет в ленте'}>
        <Toggle look="switch" title="Показывать меня другим" on={me.shown} onChange={onShown} />
      </Section>
    </div>
  );
}
