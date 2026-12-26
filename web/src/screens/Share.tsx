import { useState } from 'react';

import type { Me } from '../api';
import { shareText, summary } from '../format';
import { copy, share } from '../telegram';
import { Avatar, Cell, Section, ShareIcon, Sheet } from '../ui';

/** Кнопка «Поделиться» и окно, где видно, какая карточка уйдёт. */
export function Share({ me, small, onCopied }: { me: Me; small?: boolean; onCopied: () => void }) {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  return (
    <>
      <button type="button" className={small ? 'button small second' : 'button second'} onClick={() => setOpen(true)}><ShareIcon />Поделиться</button>
      {open && (
        <Sheet label="Поделиться карточкой" onClose={close}>
          <Section><Cell title={`${me.name}, ${me.age}`} sub={summary({ ...me.wish, home: me.home })} before={<Avatar src={me.photo} size={60} />} /></Section>
          <button type="button" className="button" onClick={() => void copy(me.share).then(() => { close(); onCopied(); })}>Скопировать ссылку</button>
          <button type="button" className="button second" onClick={() => { close(); share(me.share, shareText(me)); }}>Отправить в чат</button>
        </Sheet>
      )}
    </>
  );
}
