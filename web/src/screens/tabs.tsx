import { type ReactNode } from 'react';

import type { Card, Me, Person } from '../api';
import { ago, hasFilters, homeCost, homeTitle, nameAge, priceRange, QUESTIONS, shareText, status, unanswered } from '../format';
import { copy, openChat, share } from '../telegram';
import { Action, Avatar, Cell, Chevron, Empty, FilterIcon, LinkIcon, Pencil, Plus, Section, SendIcon, Thumb, Title, Toggle } from '../ui';
import { PersonCard } from './PersonCard';

/** Ссылка на свою карточку: нажатие на строку копирует, значок справа отправляет в чат. */
function ShareLink({ me, onCopied }: { me: Me; onCopied: () => void }) {
  return (
    <div className="card">
      <div className="share">
        <button type="button" className="cell link" onClick={() => void copy(me.share).then(onCopied)}><LinkIcon /><span className="main">Скопировать ссылку</span></button>
        <button type="button" className="send" aria-label="Отправить в чат" onClick={() => share(me.share, shareText(me))}><SendIcon /></button>
      </div>
    </div>
  );
}

/* Люди */

interface FeedProps {
  me: Me;
  person: Person | undefined;
  onAddHome: () => void;
  onFilters: () => void;
  onNext: () => void;
  /** Есть, когда лента кончилась, а пролистанных можно вернуть. */
  onAgain?: () => Promise<void>;
  onRespond: () => void;
  onHome: () => void;
  onCopied: () => void;
}

export function FeedTab({ me, person, onCopied, onAddHome, onFilters, onNext, onAgain, onRespond, onHome }: FeedProps) {
  if (!person) {
    const narrow = hasFilters(me.filters);
    return (
      <Empty title="Пока всё" picture action={
        <div className="stack">
          {onAgain && <Action onClick={onAgain}>Показать ещё раз</Action>}
          {narrow && <button type="button" className="button second" onClick={onFilters}>Изменить фильтры</button>}
          {me.shown && <div><div className="foot">Ссылка на твою карточку</div><ShareLink me={me} onCopied={onCopied} /></div>}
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
      <PersonCard key={person.id} person={person} onHome={onHome} />
      <div className="pair spring">
        <button type="button" className="button second" onClick={onNext}>Дальше</button>
        <button type="button" className="button" onClick={onRespond}>Откликнуться</button>
      </div>
    </div>
  );
}

/* Отклики */

function about({ home, okrugs, price_min, price_max }: Person): string {
  if (home) return `${homeTitle(home)}, ${home.station}`;
  return [status(home), okrugs.join(', ') || priceRange(price_min, price_max)].filter(Boolean).join(', ');
}

export function RepliesTab({ cards, onOpen }: { cards: Card[]; onOpen: (card: Card) => void }) {
  if (!cards.length) return <Empty title="Пока пусто">Здесь будут отклики и мэтчи. Откликнись на кого-нибудь первым.</Empty>;
  const group = (state: Card['state'], head: string, side: (card: Card) => ReactNode) => {
    const list = cards.filter((c) => c.state === state);
    return list.length > 0 && (
      <Section head={head}>
        {list.map((card) => (
          <div key={card.person.id} className="cell" style={{ padding: 0, gap: 0 }}>
            <button type="button" className="cell" style={{ flex: 1, minWidth: 0 }} onClick={() => onOpen(card)}>
              <Avatar src={card.person.photo} size={52} />
              <span className="main">{nameAge(card.person)}<span className="sub" style={{ display: 'block' }}>{about(card.person)}</span></span>
              {state !== 'match' && <span className="value">{side(card)}</span>}
            </button>
            {state === 'match' && side(card)}
          </div>
        ))}
      </Section>
    );
  };
  return (
    <div className="body">
      <Title>Отклики</Title>
      {group('incoming', 'Хотят познакомиться', () => <Chevron />)}
      {group('match', 'Мэтчи', (card) => card.username && (
        <button type="button" className="link" style={{ minHeight: 46, padding: '0 16px' }} onClick={() => openChat(card.username)}>Написать</button>
      ))}
      {group('waiting', 'Ждём ответа', (card) => card.at && ago(card.at))}
    </div>
  );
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
      {me.shown && <ShareLink me={me} onCopied={onCopied} />}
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
