/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Подписанная initData для обычного браузера: `cd api && go run ./cmd/devinitdata`. */
  readonly VITE_MOCK_INIT_DATA?: string;
}
