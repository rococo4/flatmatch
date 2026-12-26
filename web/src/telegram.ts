import {
  backButton,
  bindThemeParamsCssVars,
  bindViewportCssVars,
  copyTextToClipboard,
  disableVerticalSwipes,
  expandViewport,
  init,
  isMiniAppDark,
  miniApp,
  miniAppReady,
  mockTelegramEnv,
  mountBackButton,
  mountMiniAppSync,
  mountSwipeBehavior,
  mountThemeParamsSync,
  mountViewport,
  openTelegramLink,
  popup,
  requestWriteAccess,
  retrieveLaunchParams,
} from '@telegram-apps/sdk-react';

/** Настоящий клиент всегда передаёт параметры запуска в адресе страницы. */
export const insideTelegram = /tgWebApp/.test(window.location.hash + window.location.search);

/** Связывает приложение с клиентом Telegram. Бросает, если клиента нет. */
export function connect(): void {
  if (import.meta.env.DEV && !insideTelegram) pretendTelegram();
  init();
  mountMiniAppSync();
  mountThemeParamsSync();
  bindThemeParamsCssVars();
  const paint = () => { document.documentElement.dataset.theme = isMiniAppDark() ? 'dark' : 'light'; };
  paint();
  isMiniAppDark.sub(paint);
  if (mountBackButton.isAvailable()) mountBackButton();
  // Иначе, пока человек смахивает карточку, Telegram свернёт приложение.
  if (mountSwipeBehavior.isAvailable()) mountSwipeBehavior();
  if (disableVerticalSwipes.isAvailable()) disableVerticalSwipes();
  mountViewport()
    .then(() => {
      bindViewportCssVars();
      if (expandViewport.isAvailable()) expandViewport();
    })
    .catch(() => undefined); // без размеров окна теряем только отступы под вырез
  miniAppReady(); // последним: на этом Telegram убирает заставку
}

/** Показывает стрелку «Назад» в шапке Telegram. Возвращает отписку. */
export function onBack(back: () => void): () => void {
  if (!backButton.isMounted()) return () => undefined;
  backButton.show();
  const off = backButton.onClick(back);
  return () => {
    off();
    backButton.hide();
  };
}

export function openChat(username: string): void {
  const url = `https://t.me/${username}`;
  if (insideTelegram && openTelegramLink.isAvailable()) openTelegramLink(url);
  else window.open(url, '_blank');
}

/**
 * Просит разрешить боту писать. Пришедший по ссылке не нажимал «Старт», и без
 * этого бот не сможет сообщить ни об отклике, ни о мэтче. Тем, кто уже
 * разрешил, Telegram ничего не показывает.
 */
export function allowMessages(): void {
  if (!insideTelegram || !requestWriteAccess.isAvailable()) return;
  requestWriteAccess().catch(() => undefined); // уже спрашиваем или клиент старый
}

/** Открывает выбор чата. Текст можно поправить перед отправкой. */
export function share(url: string, text: string): void {
  const link = `https://t.me/share/url?url=${encodeURIComponent(url)}&text=${encodeURIComponent(text)}`;
  if (insideTelegram && openTelegramLink.isAvailable()) openTelegramLink(link);
  else window.open(link, '_blank');
}

export const copy = (text: string): Promise<void> => copyTextToClipboard(text);

/** Закрывает приложение: человек окажется в чате с ботом. */
export function closeToBot(): void {
  if (insideTelegram && miniApp.close.isAvailable()) miniApp.close();
}

export async function confirm(message: string, action: string): Promise<boolean> {
  if (!insideTelegram || !popup.show.isAvailable()) return window.confirm(message);
  const pressed = await popup.show({
    message,
    buttons: [{ id: 'yes', type: 'destructive', text: action }, { type: 'cancel' }],
  });
  return pressed === 'yes';
}

/**
 * Параметр запуска: из кнопки бота он приходит в адресе страницы, из ссылки
 * t.me/<бот>?startapp= — в параметрах запуска.
 */
export function startParam(): string {
  const fromButton = new URLSearchParams(window.location.search).get('startapp');
  if (fromButton) return fromButton;
  try {
    return retrieveLaunchParams().tgWebAppStartParam ?? '';
  } catch {
    return '';
  }
}

/**
 * Обычный браузер вместо Telegram. Подпись должна быть настоящей, её печатает
 * `cd api && go run ./cmd/devinitdata`. Адрес понимает `?as=<initData>` (войти
 * другим человеком) и `?dark`.
 */
function pretendTelegram(): void {
  const query = new URLSearchParams(window.location.search);
  const dark = query.has('dark');
  mockTelegramEnv({
    launchParams: {
      tgWebAppData: query.get('as') ?? import.meta.env.VITE_MOCK_INIT_DATA ?? 'user=%7B%22id%22%3A1%2C%22first_name%22%3A%22%22%7D&auth_date=1&hash=0&signature=0',
      tgWebAppVersion: '8.0',
      tgWebAppPlatform: 'tdesktop',
      tgWebAppThemeParams: dark
        ? { bg_color: '#212121', secondary_bg_color: '#0f0f0f', section_bg_color: '#212121', text_color: '#ffffff', hint_color: '#aaaaaa', accent_text_color: '#2990ff', button_color: '#2990ff', button_text_color: '#ffffff', destructive_text_color: '#ff5a52' }
        : { bg_color: '#ffffff', secondary_bg_color: '#efeff4', section_bg_color: '#ffffff', text_color: '#000000', hint_color: '#707579', accent_text_color: '#007aff', button_color: '#007aff', button_text_color: '#ffffff', destructive_text_color: '#d9302c' },
    },
  });
}
