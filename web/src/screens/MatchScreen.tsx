import type { Card, Me } from '../api';
import { answerText, differs, QUESTIONS, unanswered } from '../format';
import { closeToBot, openChat } from '../telegram';
import { Avatar, Cell, Compare, Screen, Section } from '../ui';

interface Props {
  me: Me;
  card: Card;
  onFillLife: () => void;
  onOpenPerson: () => void;
  onDelete: () => void;
  back: () => void;
}

export function MatchScreen({ me, card, onFillLife, onOpenPerson, onDelete, back }: Props) {
  const { person, username } = card;
  const theirs = card.life!;
  const left = unanswered(me.life).length;
  return (
    <Screen back={back} bar={username
      ? <button type="button" className="button" onClick={() => openChat(username)}>Написать {person.name_dat}</button>
      : <>
          <div className="foot" style={{ textAlign: 'center', padding: 0 }}>У {person.female ? 'неё' : 'него'} нет имени пользователя, ссылка есть в сообщении бота</div>
          <button type="button" className="button" onClick={closeToBot}>Открыть чат с ботом</button>
        </>}>
      <div className="center" style={{ gap: 8, paddingTop: 18 }}>
        <div style={{ display: 'flex' }}>
          <Avatar src={me.photo} size={88} />
          <div style={{ marginLeft: -12, display: 'flex' }}><Avatar src={person.photo} size={88} /></div>
        </div>
        <h1 style={{ marginTop: 6 }}>Это мэтч!</h1>
        <p style={{ color: 'var(--hint)' }}>Ты и {person.name} можете писать друг другу</p>
      </div>
      <Compare me="Ты" them={person.name} rows={QUESTIONS.map((q) => ({
        title: q.short, mine: answerText(q, me.life), theirs: answerText(q, theirs), differs: differs(q, me.life, theirs),
      }))} />
      {left > 0 && <Section><Cell title={<span className="link">{left === QUESTIONS.length ? 'Заполнить свои ответы' : 'Дозаполнить ответы'}</span>} onClick={onFillLife} /></Section>}
      <Section>
        <Cell title="Посмотреть карточку" onClick={onOpenPerson} />
        <button type="button" className="cell danger" onClick={onDelete}><span className="main">Удалить мэтч</span></button>
      </Section>
    </Screen>
  );
}
