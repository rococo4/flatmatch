import type { Person } from '../api';
import { freeFrom, homeCost, homeTitle, nameAge, priceRange, status } from '../format';
import { Cell, Thumb } from '../ui';

/** Карточка человека. Показывает только то, что он заполнил. */
export function PersonCard({ person, onHome }: { person: Person; onHome: () => void }) {
  const { home } = person;
  const price = priceRange(person.price_min, person.price_max);
  return (
    <article className="card person">
      <img className="photo" src={person.photo} alt={person.name} />
      <div className="info" style={{ borderTop: 0 }}>
        <h1>{nameAge(person)}</h1>
        <div className="pill">{status(home)}</div>
        <div className="about">{person.about}</div>
      </div>
      {home ? (
        <Cell title={homeTitle(home)} before={<Thumb src={home.photos[0]?.url} />} onClick={onHome}
          sub={<>{home.station}{home.free_from && `, ${freeFrom(home.free_from)}`}<br />{homeCost(home)}</>} />
      ) : (
        <>
          {person.okrugs.length > 0 && <Cell title="Округ" value={person.okrugs.join(', ')} />}
          {price && <Cell title="Цена" value={price} />}
        </>
      )}
    </article>
  );
}
