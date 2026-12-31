import { retrieveRawInitData } from '@telegram-apps/sdk-react';

export type Gender = 'male' | 'female';
export type LookFor = 'all' | 'home' | 'people';
export type State = 'none' | 'incoming' | 'waiting' | 'match';

export interface About { gender: Gender | ''; age: number; mate: 'any' | Gender; about: string }
/** Быт. Пустая строка — не ответил. */
export interface Life { smoking: string; pets: string; cleaning: string; guests: string; expenses: string }
/** Какое жильё ищет: видно в карточке. */
export interface Wish { okrugs: string[]; price_min: number | null; price_max: number | null }
/** Кого показывать в ленте: видно только самому. */
export interface Filters extends Wish { look_for: LookFor }
export interface Photo { key: string; url: string }
export interface Home {
  kind: 'room' | 'flat';
  station: string;
  okrug: string;
  residents: string;
  photos: Photo[];
  area: number | null;
  free_from: string;
  rent: number;
  bills: number | null;
  deposit: number | null;
}
export interface Me extends About { name: string; photo: string; life: Life; wish: Wish; filters: Filters; home: Home | null; joined: boolean; shown: boolean; share: string }
export interface Person extends Wish {
  id: string;
  name: string;
  name_dat: string;
  female: boolean;
  age: number;
  photo: string;
  about: string;
  home: Home | null;
}
/** Человек и то, что между вами. username и life приходят только после мэтча. */
export interface Card { person: Person; state: State; message: string; at: string | null; username: string; life: Life | null }
/** skipped — лента кончилась, но пролистанных можно показать ещё раз. */
export interface Feed { people: Person[]; skipped: boolean }
export interface Station { name: string; okrugs: string[] }

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: string[];

  constructor(status: number, code: string, fields: string[] = []) {
    super(code);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

/** Запрос от имени открывшего: Telegram подписал initData, сервер проверит. */
async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const raw = body instanceof Blob;
  const response = await fetch(`/api/v1${path}`, {
    method,
    headers: { Authorization: `tma ${retrieveRawInitData() ?? ''}` },
    body: body === undefined || raw ? (body as Blob | undefined) : JSON.stringify(body),
  });
  const text = await response.text();
  if (!response.ok) {
    let error = { code: 'unknown', fields: [] as string[] };
    try {
      error = { ...error, ...JSON.parse(text) };
    } catch {
      // Ответил не наш сервер, а, например, прокси.
    }
    throw new ApiError(response.status, error.code, error.fields ?? []);
  }
  return (text ? JSON.parse(text) : undefined) as T;
}

export const api = {
  me: () => call<Me>('GET', '/me'),
  saveAbout: (about: About) => call<Me>('PUT', '/me/about', about),
  savePhoto: async (file: File) => call<Me>('PUT', '/me/photo', await shrink(file)),
  saveLife: (life: Life) => call<Me>('PUT', '/me/life', life),
  saveWish: (wish: Wish) => call<Me>('PUT', '/me/wish', wish),
  saveFilters: (filters: Filters) => call<Me>('PUT', '/me/filters', filters),
  saveShown: (shown: boolean) => call<Me>('PUT', '/me/shown', { shown }),
  saveSource: (source: string) => call<void>('PUT', '/me/source', { source }),
  saveHome: (home: Home) => call<Me>('PUT', '/me/home', home),
  deleteHome: () => call<Me>('DELETE', '/me/home'),
  addHomePhoto: async (file: File) => call<Photo>('POST', '/me/home/photos', await shrink(file)),

  stations: () => call<Station[]>('GET', '/stations'),
  feed: () => call<Feed>('GET', '/feed'),
  showSkipped: () => call<void>('DELETE', '/feed/skipped'),
  responses: () => call<Card[]>('GET', '/responses'),
  person: (id: string) => call<Card>('GET', `/people/${id}`),
  pass: (id: string) => call<void>('POST', `/people/${id}/pass`),
  /** Свайп вправо: только для статистики, сам отклик уходит в respond. */
  like: (id: string) => call<void>('POST', `/people/${id}/like`),
  respond: (id: string, message: string) => call<{ state: State }>('POST', `/people/${id}/response`, { message }),
  accept: (id: string) => call<void>('POST', `/people/${id}/accept`),
  /** Забрать свой отклик или отказать на чужой. Мэтч так не удалить: на него 404. */
  remove: (id: string) => call<void>('DELETE', `/people/${id}/response`),
  unmatch: (id: string) => call<void>('DELETE', `/people/${id}/match`),
};

const MAX_SIDE = 1280;

/**
 * Уменьшает фото перед отправкой. Заодно пропадают координаты съёмки из EXIF, а
 * HEIC с айфона становится обычным JPEG.
 */
async function shrink(file: File): Promise<Blob> {
  let image: ImageBitmap;
  try {
    image = await createImageBitmap(file);
  } catch {
    throw new ApiError(415, 'bad_image');
  }
  const scale = Math.min(1, MAX_SIDE / Math.max(image.width, image.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.round(image.width * scale);
  canvas.height = Math.round(image.height * scale);
  canvas.getContext('2d')!.drawImage(image, 0, 0, canvas.width, canvas.height);
  image.close();
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new ApiError(415, 'bad_image'))), 'image/jpeg', 0.85),
  );
}
