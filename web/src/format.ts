import { ApiError, type Filters, type Home, type Life, type Me, type Person, type Wish } from './api';

const NBSP = '\u00a0';

export const rubles = (n: number) => `${String(n).replace(/\B(?=(\d{3})+$)/g, NBSP)}${NBSP}₽`;

export const homeTitle = (home: Home) => (home.kind === 'flat' ? 'Квартира' : 'Комната');

export const homeCost = (home: Home) =>
  home.bills === null ? `${rubles(home.rent)} без счетов` : `${rubles(home.rent + home.bills)} со счетами`;

const MONTHS = ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря'];

/** «с 1 февраля», а если дата уже прошла — «сейчас». */
export function freeFrom(date: string, today = new Date()): string {
  const [year, month, day] = date.split('-').map(Number);
  if (new Date(year, month - 1, day) <= today) return 'сейчас';
  const withYear = year > today.getFullYear() + 1 ? ` ${year}` : '';
  return `с ${day} ${MONTHS[month - 1]}${withYear}`;
}

export function priceRange(min: number | null, max: number | null): string {
  if (min !== null && max !== null) return min === max ? rubles(max) : `${rubles(min).slice(0, -2)}–${rubles(max)}`;
  if (max !== null) return `до ${rubles(max)}`;
  return min !== null ? `от ${rubles(min)}` : '';
}

export const NO_FILTERS: Filters = { look_for: 'all', okrugs: [], price_min: null, price_max: null };

export const hasFilters = (f: Filters) => f.look_for !== 'all' || f.okrugs.length > 0 || f.price_min !== null || f.price_max !== null;

/** Перепутал «от» и «до» — поменяем за него. */
export function tidy<T extends Wish>(wish: T): T {
  const min = wish.price_min || null; // ноль значит «любая»
  const max = wish.price_max || null;
  const swapped = min !== null && max !== null && min > max;
  return { ...wish, price_min: swapped ? max : min, price_max: swapped ? min : max };
}

export const status = (home: unknown) => (home ? 'Есть жильё' : 'Ищет жильё');

/** Одной строкой: что за жильё или какое ищет. */
export function summary({ home, okrugs, price_min, price_max }: Wish & { home: Home | null }): string {
  if (home) return `${homeTitle(home)}, ${home.station}`;
  return [status(home), okrugs.join(', ') || priceRange(price_min, price_max)].filter(Boolean).join(', ');
}

/** Своя карточка глазами других. */
export const asPerson = (me: Me): Person => ({
  ...me.wish, id: '', name: me.name, name_dat: me.name, female: me.gender === 'female', age: me.age, photo: me.photo, about: me.about, home: me.home,
});

export const nameAge = (person: Person) => `${person.name}, ${person.age}`;

/** Объявление от первого лица, которое человек отправит в чат вместе со ссылкой. */
export function shareText({ name, age, about, home, wish }: Me): string {
  const what = home
    ? `Ищу соседа: ${homeTitle(home).toLowerCase()}, метро ${home.station}, ${homeCost(home)}`
    : ['Ищу жильё в Москве', [wish.okrugs.join(', '), priceRange(wish.price_min, wish.price_max)].filter(Boolean).join(', ')].filter(Boolean).join(': ');
  return `${name}, ${age}. ${what}.\n${about}\n\n${home ? 'Фото и подробности по ссылке, там же можно откликнуться.' : 'Откликнуться можно по ссылке.'}`;
}

export function plural(n: number, one: string, few: string, many: string): string {
  const tens = n % 100;
  const units = n % 10;
  if (units === 1 && tens !== 11) return one;
  return units >= 2 && units <= 4 && (tens < 12 || tens > 14) ? few : many;
}

/** «вчера», «5 минут назад»: только для списка откликов. */
export function ago(at: string, now = Date.now()): string {
  const minutes = Math.floor((now - Date.parse(at)) / 60_000);
  if (minutes < 60) return minutes < 1 ? 'сейчас' : `${minutes} мин`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} ч`;
  const days = Math.floor(hours / 24);
  return days === 1 ? 'вчера' : `${days} ${plural(days, 'день', 'дня', 'дней')}`;
}

export interface Question {
  key: keyof Life;
  title: string;
  /** Как вопрос называется в сравнении. */
  short: string;
  options: { value: string; label: string; short: string }[];
}

const option = (value: string, label: string, short = label.toLowerCase()) => ({ value, label, short });

export const QUESTIONS: Question[] = [
  { key: 'smoking', title: 'Курение', short: 'Курение', options: [option('no', 'Не курю'), option('outside', 'На улице'), option('home', 'Дома')] },
  { key: 'pets', title: 'Домашние животные', short: 'Животные', options: [option('have', 'Есть'), option('fine', 'Не против'), option('against', 'Против')] },
  { key: 'cleaning', title: 'Уборка', short: 'Уборка', options: [option('tidy', 'За чистоту'), option('schedule', 'По графику'), option('as_it_goes', 'Как выйдет')] },
  { key: 'guests', title: 'Гости', short: 'Гости', options: [option('none', 'Без гостей'), option('sometimes', 'Иногда гости', 'иногда'), option('often', 'Часто гости', 'часто')] },
  { key: 'expenses', title: 'Общие траты', short: 'Траты', options: [option('equally', 'Пополам'), option('receipts', 'По чекам'), option('agreed', 'По договорённости', 'договоримся')] },
];

export const unanswered = (life: Life) => QUESTIONS.filter((q) => !life[q.key]);

export const answerText = (q: Question, life: Life) => q.options.find((o) => o.value === life[q.key])?.short ?? '—';

/**
 * Расходятся ли ответы. Про животных мешает только «против» у одного при животном
 * у другого, «по договорённости» подходит к любому ответу, в остальном любые два
 * разных ответа — повод поговорить.
 */
export function differs(q: Question, a: Life, b: Life): boolean {
  const pair = [a[q.key], b[q.key]];
  if (pair.includes('')) return false;
  if (q.key === 'pets') return pair.includes('against') && pair.includes('have');
  if (q.key === 'expenses' && pair.includes('agreed')) return false;
  return pair[0] !== pair[1];
}

export function errorText(error: unknown): string {
  if (!(error instanceof ApiError)) return 'Нет связи. Проверь интернет и попробуй ещё раз';
  switch (error.code) {
    case 'bad_image':
      return 'Не получилось прочитать фото. Попробуй другое';
    case 'too_large':
      return 'Фото слишком большое';
    case 'invalid':
      return error.fields.some((f) => f.startsWith('price')) ? 'Проверь цену: не больше 1 000 000 ₽' : 'Проверь, всё ли заполнено верно';
    case 'not_found':
      return 'Эту карточку сейчас не открыть';
    case 'too_many_photos':
      return 'Слишком много фото. Попробуй через час';
    default:
      return 'Что-то сломалось. Попробуй ещё раз';
  }
}
