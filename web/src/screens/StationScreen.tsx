import { useState } from 'react';

import type { Station } from '../api';
import { Cell, Screen, Section, Title } from '../ui';

const plain = (s: string) => s.toLowerCase().replaceAll('ё', 'е');

export function StationScreen({ stations, onPick, back }: { stations: Station[]; onPick: (station: Station) => void; back: () => void }) {
  const [query, setQuery] = useState('');
  const wanted = plain(query.trim());
  // Сначала те, что начинаются с запроса: по «сок» первым идёт «Сокол».
  const found = stations
    .filter((s) => plain(s.name).includes(wanted))
    .toSorted((a, b) => Number(plain(b.name).startsWith(wanted)) - Number(plain(a.name).startsWith(wanted)));
  return (
    <Screen back={back}>
      <Title>Метро</Title>
      <Section>
        <div className="cell">
          <input autoFocus aria-label="Найти станцию" placeholder="Найти станцию" value={query} style={{ textAlign: 'left' }} onChange={(e) => setQuery(e.target.value)} />
        </div>
      </Section>
      {found.length > 0
        ? <Section>{found.map((s) => <Cell key={s.name} title={s.name} value={s.okrugs.join(', ')} onClick={() => onPick(s)} />)}</Section>
        : <div className="foot">Такой станции нет</div>}
    </Screen>
  );
}
