import { useRef, useState } from 'react';

import { api, ApiError, type Home, type Photo, type Station } from '../api';
import { errorText } from '../format';
import { confirm } from '../telegram';
import { useRequired } from '../required';
import { Action, Cell, Field, NumberField, PhotoGrid, Screen, Section, Segments, Title } from '../ui';
import { StationScreen } from './StationScreen';

interface Props {
  home: Home | null;
  stations: Station[];
  onSave: (home: Home) => Promise<void>;
  onDelete?: () => Promise<void>;
  back: () => void;
}

const EMPTY: Home = {
  kind: 'room', station: '', okrug: '', residents: '', photos: [], area: null, free_from: '', rent: 0, bills: null, deposit: null,
};

/** Своё жильё: добавить или поправить. */
export function HomeScreen({ home, stations, onSave, onDelete, back }: Props) {
  const [draft, setDraft] = useState<Home>(home ?? EMPTY);
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState('');
  const [loading, setLoading] = useState(0);
  const uploads = useRef<Promise<void>[]>([]);
  const photos = useRef(draft.photos); // сохранение дожидается загрузок и берёт свежий список
  const set = (patch: Partial<Home>) => setDraft((d) => ({ ...d, ...patch }));
  const flat = draft.kind === 'flat';

  const guard = async (work: () => Promise<void>) => {
    setProblem('');
    try {
      await work();
    } catch (error) {
      setProblem(error instanceof ApiError && error.code === 'invalid' ? 'Проверь цифры и дату' : errorText(error));
    }
  };
  const setPhotos = (next: Photo[]) => { photos.current = next; set({ photos: next }); };
  const addPhoto = (file: File) => {
    setLoading((n) => n + 1);
    const upload = guard(async () => {
      const photo = await api.addHomePhoto(file);
      setPhotos([...photos.current, photo]); // список читаем после загрузки: рядом могла закончиться другая
    });
    uploads.current.push(upload.finally(() => setLoading((n) => n - 1)));
  };
  const { left, wrong, ready } = useRequired([!draft.station && 'метро', !draft.rent && 'цена в месяц'].filter((x) => typeof x === 'string'));
  const note = problem || (left.length ? `Осталось: ${left.join(', ')}` : '');
  const save = () => {
    setProblem('');
    if (!ready()) return;
    return guard(async () => {
      await Promise.all(uploads.current);
      await onSave({ ...draft, photos: photos.current });
    });
  };

  if (picking) {
    return <StationScreen stations={stations} back={() => setPicking(false)}
      onPick={(s) => { set({ station: s.name, okrug: s.okrugs[0] }); setPicking(false); }} />;
  }
  return (
    <Screen back={back} bar={<>
      {note && <div className="problem" role="alert">{note}</div>}
      <Action onClick={save}>{home ? 'Сохранить' : 'Добавить в профиль'}</Action>
    </>}>
      <Title>Твоё жильё</Title>
      <div>
        <div className="head">Что предлагаешь соседу</div>
        <Segments label="Что предлагаешь соседу" value={draft.kind} onChange={(kind) => kind && set({ kind })}
          options={[{ value: 'room', label: 'Комнату' }, { value: 'flat', label: 'Квартиру' }]} />
        <div className="foot">{flat ? 'Снимаете квартиру вместе' : 'У соседа будет своя комната'}</div>
      </div>
      <Section head="Где это">
        <Cell title="Метро" value={draft.station ? `${draft.station}, ${draft.okrug}` : 'выбери'} wrong={wrong('метро')} onClick={() => setPicking(true)} />
        <Field title="Сейчас живут" value={draft.residents} onChange={(residents) => set({ residents })} placeholder="например, я и кот" maxLength={60} />
      </Section>
      <Section head={flat ? 'Квартира' : 'Комната'}>
        <PhotoGrid photos={draft.photos} loading={loading} max={10} onAdd={addPhoto} onRemove={(key) => setPhotos(draft.photos.filter((p) => p.key !== key))} />
        <NumberField title="Площадь, м²" value={draft.area} onChange={(area) => set({ area })} placeholder="не указана" />
        <Field title="Свободна с" type="date" value={draft.free_from} onChange={(free_from) => set({ free_from })} />
      </Section>
      <Section head="Деньги, ₽ с человека">
        <NumberField title="В месяц" money value={draft.rent || null} onChange={(rent) => set({ rent: rent ?? 0 })} placeholder="сколько" wrong={wrong('цена в месяц')} />
        <NumberField title="Счета" money value={draft.bills} onChange={(bills) => set({ bills })} placeholder="не знаю" />
        <NumberField title="Депозит" money value={draft.deposit} onChange={(deposit) => set({ deposit })} placeholder="не указан" />
      </Section>
      {home && onDelete && <button type="button" className="danger" style={{ minHeight: 44 }} onClick={() => void guard(async () => {
        if (await confirm('Убрать жильё? Описание и фото удалятся.', 'Убрать')) await onDelete();
      })}>Убрать жильё</button>}
    </Screen>
  );
}
