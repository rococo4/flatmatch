import type { Person } from '../api';
import { freeFrom, homeTitle, rubles } from '../format';
import { Cell, Screen, Section } from '../ui';

/** Чужое жильё целиком. */
export function HomeView({ person, onRespond, back }: { person: Person; onRespond?: () => void; back: () => void }) {
  const home = person.home!;
  const rows = [
    ['Площадь', home.area && `${home.area} м²`],
    ['Живут', home.residents],
    ['Свободна', home.free_from && freeFrom(home.free_from)],
  ].filter(([, value]) => value);
  return (
    <Screen back={back} bar={onRespond && <button type="button" className="button" onClick={onRespond}>Откликнуться {person.name_dat}</button>}>
      <Section>
        <div>
          {home.photos.length > 0 && <div className="gallery">{home.photos.map((p) => <img key={p.key} src={p.url} alt="Фото жилья" />)}</div>}
          <div style={{ padding: '14px 16px 12px' }}>
            <h1>{homeTitle(home)}</h1>
            <p style={{ marginTop: 4, color: 'var(--hint)' }}>{home.station}, {home.okrug}</p>
          </div>
        </div>
        {rows.map(([title, value]) => <Cell key={title} title={title} value={value} />)}
      </Section>
      <Section head="Деньги с человека">
        <Cell title="В месяц" value={rubles(home.rent)} />
        {home.bills !== null && <Cell title="Счета" value={`около ${rubles(home.bills)}`} />}
        {home.deposit !== null && <Cell title="Депозит" value={home.deposit ? rubles(home.deposit) : 'без депозита'} />}
      </Section>
    </Screen>
  );
}
