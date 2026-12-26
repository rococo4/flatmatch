import { Fragment, useCallback, useEffect, useRef, useState, type ReactNode } from 'react';

import { api, ApiError, type About, type Card, type Feed, type Filters, type Home, type Life, type Me, type Person, type Station, type Wish } from './api';
import { errorText, unanswered } from './format';
import { AboutScreen } from './screens/AboutScreen';
import { FiltersScreen } from './screens/FiltersScreen';
import { HomeScreen } from './screens/HomeScreen';
import { HomeView } from './screens/HomeView';
import { LifeScreen } from './screens/LifeScreen';
import { MatchScreen } from './screens/MatchScreen';
import { PersonScreen } from './screens/PersonScreen';
import { RespondScreen } from './screens/RespondScreen';
import { FeedTab, ProfileTab, RepliesTab } from './screens/tabs';
import { WishScreen } from './screens/WishScreen';
import { allowMessages, confirm, startParam } from './telegram';
import { Avatar, DevNav, Empty, Toast } from './ui';

type Tab = 'people' | 'replies' | 'me';

/** Экран поверх вкладок. Они складываются стопкой, «Назад» снимает верхний. */
type View =
  | { name: 'about' | 'wish' | 'filters' | 'life' | 'myHome' }
  | { name: 'theirHome' | 'respondLife' | 'respond'; person: Person }
  | { name: 'person' | 'match' | 'matchLife'; card: Card };

const REFRESH_MS = 20_000;

export function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [failure, setFailure] = useState<unknown>(null);
  const [stations, setStations] = useState<Station[]>([]);

  const load = useCallback(async () => {
    setFailure(null);
    try {
      const [profile, list] = await Promise.all([api.me(), api.stations()]);
      setStations(list);
      setMe(profile);
    } catch (error) {
      setFailure(error);
    }
  }, []);
  useEffect(() => { void load(); }, [load]);

  // Откуда человек пришёл: код размещения или чужая карточка. Важен только первый.
  useEffect(() => {
    const source = startParam().startsWith('s_') ? 'share' : startParam().match(/^src_([a-z0-9_]{1,32})$/)?.[1];
    if (source) api.saveSource(source).catch(() => undefined);
  }, []);

  if (failure) {
    const status = failure instanceof ApiError ? failure.status : 0;
    if (status === 403) return <div className="screen"><Empty title="Доступ закрыт">Анкету заблокировал модератор.</Empty></div>;
    return (
      <div className="screen">
        <Empty title={status === 401 ? 'Открой заново' : 'Не загрузилось'}
          action={status !== 401 && <button type="button" className="button" style={{ padding: '0 24px' }} onClick={load}>Попробовать ещё раз</button>}>
          {status === 401 ? 'Закрой приложение и открой его из чата с ботом.' : errorText(failure)}
        </Empty>
      </div>
    );
  }
  if (!me) return <div className="screen" aria-busy="true" />;
  return me.joined ? <Main me={me} setMe={setMe} stations={stations} /> : <Welcome me={me} setMe={setMe} stations={stations} />;
}

interface Common { me: Me; setMe: (me: Me) => void; stations: Station[] }

const aboutOf = ({ gender, age, mate, about }: Me): About => ({ gender, age, mate, about });

/** Первый вход: «О тебе», а для тех, кто зовёт к себе, ещё и жильё. */
function Welcome({ me, setMe, stations }: Common) {
  const [draft, setDraft] = useState(() => aboutOf(me));
  const [askHome, setAskHome] = useState(false);
  const join = async () => {
    setMe(await api.saveAbout(draft));
    allowMessages();
  };

  if (askHome) {
    // Сначала жильё, потом анкета: иначе бросивший на полпути попал бы в ленту как «Ищет жильё».
    return <HomeScreen home={me.home} stations={stations} back={() => setAskHome(false)}
      onSave={async (home) => { await api.saveHome(home); await join(); }} />;
  }
  return <AboutScreen me={me} draft={draft} onDraft={setDraft} onPhoto={async (file) => setMe(await api.savePhoto(file))}
    onDone={async (wantsHome) => (wantsHome ? setAskHome(true) : join())} />;
}

function Main({ me, setMe, stations }: Common) {
  const [tab, setTab] = useState<Tab>('people');
  const [views, setViews] = useState<View[]>([]);
  const [toast, setToast] = useState('');
  const [draft, setDraft] = useState<About>(() => aboutOf(me));

  const open = useCallback((view: View) => setViews((v) => [...v, view]), []);
  const back = useCallback(() => setViews((v) => v.slice(0, -1)), []);
  /** Закрывает экран после сохранения, если человек сам не ушёл с него раньше ответа. */
  const close = (name: View['name']) => setViews((v) => (v.at(-1)?.name === name ? v.slice(0, -1) : v));
  const home = useCallback((to?: Tab) => { setViews([]); if (to) setTab(to); }, []);
  const hideToast = useCallback(() => setToast(''), []);
  const copied = () => setToast('Ссылка скопирована');

  /* Лента */

  const [feed, setFeed] = useState<Feed | null>(null);
  const seen = useRef(new Set<string>()); // кого уже убрали с экрана
  const passing = useRef<Promise<unknown>>(Promise.resolve()); // «Дальше», ещё не дошедшие до сервера
  const loadFeed = useCallback(async () => {
    await passing.current;
    try {
      const next = await api.feed();
      setFeed({ ...next, people: next.people.filter((p) => !seen.current.has(p.id)) });
    } catch (error) {
      setFeed((f) => f ?? { people: [], skipped: false });
      setToast(errorText(error));
    }
  }, []);
  useEffect(() => { void loadFeed(); }, [loadFeed]);

  /** Убирает человека из ленты; на последнем спрашивает у сервера ещё. */
  const drop = (id: string) => {
    seen.current.add(id);
    const left = (feed?.people ?? []).filter((p) => p.id !== id);
    setFeed(left.length ? { people: left, skipped: false } : null);
    if (!left.length) void loadFeed();
  };

  const next = (id: string) => {
    passing.current = Promise.allSettled([passing.current, api.pass(id)]);
    drop(id);
  };
  const showSkipped = async () => {
    try {
      await api.showSkipped();
      seen.current.clear();
      await loadFeed();
    } catch (error) {
      setToast(errorText(error));
    }
  };

  /* Отклики */

  const [cards, setCards] = useState<Card[]>([]);
  const loadCards = useCallback(async () => {
    try {
      setCards(await api.responses());
    } catch {
      // Фоновое обновление: останется прошлый список.
    }
  }, []);
  useEffect(() => {
    const refresh = () => { if (document.visibilityState === 'visible') void loadCards(); };
    refresh();
    const timer = setInterval(refresh, REFRESH_MS);
    document.addEventListener('visibilitychange', refresh);
    return () => { clearInterval(timer); document.removeEventListener('visibilitychange', refresh); };
  }, [loadCards]);

  /* Человек */

  const openPerson = useCallback(async (id: string) => {
    try {
      const card = await api.person(id);
      open({ name: card.state === 'match' ? 'match' : 'person', card });
    } catch (error) {
      setToast(errorText(error));
      void loadCards();
    }
  }, [open, loadCards]);

  // Кнопка бота (p_) и чужая ссылка (s_) открывают приложение сразу на человеке.
  const started = useRef(false);
  useEffect(() => {
    const id = startParam().match(/^[ps]_(.+)$/)?.[1];
    if (id && !started.current) void openPerson(id);
    started.current = true;
  }, [openPerson]);

  const respond = (person: Person) => open({ name: unanswered(me.life).length ? 'respondLife' : 'respond', person });

  const send = async (person: Person, message: string) => {
    const { state } = await api.respond(person.id, message);
    drop(person.id);
    void loadCards();
    home();
    if (state === 'match') await openPerson(person.id);
    else setToast('Отклик отправлен');
    allowMessages();
  };

  /** Прекращает отношения и возвращает к списку. */
  const remove = async (person: Person, done: string) => {
    try {
      await api.remove(person.id);
      setToast(done);
    } catch (error) {
      setToast(errorText(error));
    }
    seen.current.add(person.id);
    await loadCards();
    home('replies');
  };
  const accept = async (person: Person) => {
    try {
      await api.accept(person.id);
    } catch (error) {
      setToast(errorText(error));
      await loadCards();
      return home('replies');
    }
    void loadCards();
    home('replies');
    await openPerson(person.id);
  };
  const deleteMatch = async (person: Person) => {
    const text = `Удалить мэтч? Вы с ${person.female ? 'ней' : 'ним'} больше не увидите друг друга в Flat Match. Вернуть нельзя.`;
    if (await confirm(text, 'Удалить')) await remove(person, 'Мэтч удалён');
  };

  /* Своё */

  const saveWish = async (wish: Wish) => { setMe(await api.saveWish(wish)); close('wish'); void loadFeed(); };
  const saveFilters = async (filters: Filters) => {
    setMe(await api.saveFilters(filters));
    setFeed(null);
    home('people');
    await loadFeed();
  };
  const saveLife = async (life: Life) => setMe(await api.saveLife(life));
  const saveHome = async (value: Home) => {
    setMe(await api.saveHome(value));
    close('myHome');
    setToast(me.home ? 'Сохранено' : 'Жильё в профиле');
    void loadFeed();
  };
  const deleteHome = async () => { setMe(await api.deleteHome()); close('myHome'); void loadFeed(); };
  const saveShown = async (shown: boolean) => {
    try {
      setMe(await api.saveShown(shown));
    } catch (error) {
      setToast(errorText(error));
    }
  };

  const view = views.at(-1);
  const screen = view && (() => {
    switch (view.name) {
      case 'about':
        return <AboutScreen me={me} draft={draft} onDraft={setDraft} back={back} onPhoto={async (file) => setMe(await api.savePhoto(file))}
          onDone={async () => { setMe(await api.saveAbout(draft)); close('about'); void loadFeed(); }} />;
      case 'filters':
        return <FiltersScreen filters={me.filters} onSave={saveFilters} back={back} />;
      case 'wish':
        return <WishScreen wish={me.wish} onSave={saveWish} back={back} />;
      case 'life':
        return <LifeScreen life={me.life} done="Сохранить" back={back} onSave={async (life) => { await saveLife(life); close('life'); }} />;
      case 'myHome':
        return <HomeScreen home={me.home} stations={stations} onSave={saveHome} onDelete={deleteHome} back={back} />;
      case 'theirHome': {
        const known = cards.some((c) => c.person.id === view.person.id);
        return <HomeView person={view.person} back={back} onRespond={known ? undefined : () => respond(view.person)} />;
      }
      case 'respondLife': {
        const next = () => setViews((v) => (v.at(-1)?.name === 'respondLife' ? [...v.slice(0, -1), { name: 'respond', person: view.person }] : v));
        return <LifeScreen life={me.life} onlyMissing done="Дальше" back={back} onSkip={next} onSave={async (life) => { await saveLife(life); next(); }} />;
      }
      case 'respond':
        return <RespondScreen me={me} person={view.person} back={back} onSend={(message) => send(view.person, message)} />;
      case 'person': {
        const { person } = view.card;
        return <PersonScreen card={view.card} back={back} onHome={() => open({ name: 'theirHome', person })} onRespond={() => respond(person)}
          onAccept={() => accept(person)} onDecline={() => remove(person, 'Скрыли на неделю')} onWithdraw={() => remove(person, 'Отклик удалён')} />;
      }
      case 'match':
        return <MatchScreen me={me} card={view.card} back={back} onFillLife={() => open({ name: 'matchLife', card: view.card })}
          onOpenPerson={() => open({ name: 'person', card: view.card })} onDelete={() => void deleteMatch(view.card.person)} />;
      case 'matchLife':
        return <LifeScreen life={me.life} onlyMissing done="Готово" back={back} onSkip={back} onSave={async (life) => { await saveLife(life); close('matchLife'); }} />;
    }
  })();

  const incoming = cards.filter((c) => c.state === 'incoming').length;
  const current = feed?.people[0];
  return (
    <>
      {screen ? <Fragment key={views.length}>{screen}</Fragment> : (
        <div className="screen">
          <DevNav />
          {tab === 'people' && (feed === null
            ? <div className="feed" aria-busy="true" />
            : <FeedTab me={me} person={current} onCopied={copied}
                onAddHome={() => open({ name: 'myHome' })} onFilters={() => open({ name: 'filters' })}
                onNext={() => next(current!.id)} onAgain={feed.skipped ? showSkipped : undefined}
                onRespond={() => respond(current!)} onHome={() => open({ name: 'theirHome', person: current! })} />)}
          {tab === 'replies' && <RepliesTab cards={cards} onOpen={(card) => void openPerson(card.person.id)} />}
          {tab === 'me' && <ProfileTab me={me} onAbout={() => { setDraft(aboutOf(me)); open({ name: 'about' }); }} onWish={() => open({ name: 'wish' })}
            onLife={() => open({ name: 'life' })} onHome={() => open({ name: 'myHome' })} onShown={(shown) => void saveShown(shown)} onCopied={copied} />}
          <Tabs tab={tab} incoming={incoming} photo={me.photo} onChange={(next) => { setTab(next); if (next === 'replies') void loadCards(); }} />
        </div>
      )}
      {toast && <Toast text={toast} onDone={hideToast} />}
    </>
  );
}

function Tabs({ tab, incoming, photo, onChange }: { tab: Tab; incoming: number; photo: string; onChange: (tab: Tab) => void }) {
  const item = (key: Tab, label: string, icon: ReactNode) => (
    <button type="button" aria-current={tab === key ? 'page' : undefined} onClick={() => onChange(key)}>{icon}<span>{label}</span></button>
  );
  const line = { fill: 'none', stroke: 'currentColor', strokeWidth: 2.2, strokeLinecap: 'round', strokeLinejoin: 'round' } as const;
  return (
    <nav className="tabs" aria-label="Разделы">
      {item('people', 'Люди', (
        <svg width="28" height="26" viewBox="0 0 28 26" aria-hidden="true"><g {...line}><circle cx="10.5" cy="8" r="4.6" /><path d="M2 23 q0 -7.5 8.5 -7.5 t8.5 7.5" /><path d="M18 3.8 a4.6 4.6 0 0 1 0 8.4 M21.5 16 q4.5 1.6 4.5 7" /></g></svg>
      ))}
      {item('replies', 'Отклики', (
        <span style={{ position: 'relative', display: 'flex' }}>
          <svg width="28" height="26" viewBox="0 0 28 26" aria-hidden="true"><path d="M14 3 C7 3 2.5 7 2.5 12.2 c0 3 1.5 5.4 4 7 L5.8 23.5 l5 -2.3 q1.5 .3 3.2 .3 c7 0 11.5 -4 11.5 -9.3 S21 3 14 3 Z" {...line} /></svg>
          {incoming > 0 && <span className="badge">{incoming}</span>}
        </span>
      ))}
      {item('me', 'Профиль', <Avatar src={photo} size={26} />)}
    </nav>
  );
}
