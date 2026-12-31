# Flat Match

Telegram Mini App: найти, с кем жить в Москве. Что это и как устроено —
[`CLAUDE.md`](./CLAUDE.md), спека продукта. Прод — [flatmatch.ru](https://flatmatch.ru).

## Посмотреть у себя без Telegram

Нужны Docker, Go и Node.

```sh
(cd web && npm install)     # один раз
scripts/dev-local.sh        # Ctrl+C — остановить, --fresh — с пустой базой
```

- http://localhost:5173 — приложение, вход уже подделан; `?dark` — тёмная тема.
- http://localhost:8099 — чаты бота: заглушка вместо Telegram, кнопки работают.

База отдельная, `flatmatch_local`, в ней шесть выдуманных людей. Пока стенд
запущен:

```sh
cd api
export BOT_TOKEN=1:local DATABASE_URL='postgres://flatmatch:flatmatch@localhost:5432/flatmatch_local?sslmode=disable' PHOTO_DIR=.data/local-photos
go run ./cmd/devseed -to 777000001              # отклики тебе
go run ./cmd/devinitdata -id 42 -name Вера      # вход другим человеком
```

Напечатанную строку вставь в адрес, закодировав: `http://localhost:5173/?as=…`.

## Запуск с настоящим ботом

`scripts/dev-up.sh` поднимает базу, фронт, HTTPS-туннель и api, адрес туннеля сам
впишет в `.env`. Остановить — `scripts/dev-down.sh`. Один раз нужно
`cp .env.example .env`, `brew install cloudflared` и отдельный тестовый бот: заведи
его у @BotFather (`/newbot`) и положи токен в `.env.local` строкой `BOT_TOKEN=…`.
С боевым ботом скрипт не запустится: два процесса с одним токеном мешают друг
другу, и прод остановится.

База со схемой до декабря 2026 не подойдёт: api скажет
`relation "users" already exists`. Переименуй её или создай другую и поправь
`DATABASE_URL`.

### Туннель для HTTPS

Telegram открывает Mini App только по HTTPS, поэтому локальный `localhost:5173`
нужно выставить наружу.

```sh
brew install cloudflared
cloudflared tunnel --url http://localhost:5173
```

Команда напечатает адрес вида `https://something-random.trycloudflare.com`.
Положи его в `APP_URL` в `.env`. Адрес меняется при каждом перезапуске
туннеля — не забывай обновлять.

Альтернатива: `ngrok http 5173`. Оба домена уже разрешены в
`web/vite.config.ts` (`allowedHosts`).

### Mini App в BotFather

@BotFather → `/mybots` → выбери бота → **Bot Settings** → **Configure Mini App**
→ **Enable Mini App** → вставь адрес туннеля.

## Проверки

```sh
cd api && go vet ./... && \
  TEST_DATABASE_URL='postgres://flatmatch:flatmatch@localhost:5432/postgres?sslmode=disable' go test ./...
cd web && npx tsc -b && npx oxlint
```

Каждый тест создаёт себе пустую базу и удаляет её. Без `TEST_DATABASE_URL`
сквозные тесты молча пропускаются.

## Деплой

Прод уже поднят: **[flatmatch.ru](https://flatmatch.ru)**, одна машина
(Timeweb Cloud, Амстердам, Ubuntu 24.04), docker compose, Caddy впереди с
сертификатом от Let's Encrypt. Kubernetes, Redis и очередей нет и не
планируется.

Доступ — по алиасу из `~/.ssh/config`. sshd слушает и 22, и 2222: в части
сетей (в том числе в домашней у основателя) исходящий 22 закрыт, поэтому
ходим на 2222; 22 оставлен как запасной вход с других сетей, если drop-in с
портом поедет:

```
Host flatmatch
    HostName 72.56.92.50
    Port 2222
    User root
    IdentityFile ~/.ssh/flatmatch
```

Графики — в Grafana соседа, папка «Flat Match»: [продукт](https://grafana.parareplik.ru/d/flatmatch-product/)
и [сервис](https://grafana.parareplik.ru/d/flatmatch-service/). Как устроено — `monitoring/`.

На машине есть сосед, `parareplik.ru`: он выходит в интернет через наш Caddy, маршруты
подключает `docker-compose.override.yml`, который лежит только на сервере. Не удалять;
`deploy.sh` проверяет, что после выкатки все сайты по-прежнему отвечают.

Код живёт в приватном GitHub-репозитории `rococo4/flatmatch` (`origin`,
с Мака по HTTPS). `/opt/flatmatch` на сервере — его клон: читает GitHub по
deploy-ключу `/root/.ssh/flatmatch_deploy` (только чтение, зарегистрирован в
Settings → Deploy keys репозитория; на сервере в `/root/.ssh/config` блок
`Host github.com` с этим `IdentityFile`). Там же поднят стек: `postgres`,
`api`, `caddy` (Caddy отдаёт собранный фронт, проксирует `/api` и
`/media`). В BotFather у бота прописан `https://flatmatch.ru`.

### Выкатка

```sh
scripts/deploy.sh          # хост flatmatch по умолчанию
scripts/deploy.sh <host>   # другой алиас, если машин станет две
```

Выкатывается то, что лежит в `origin/main`, а не локальное дерево. Скрипт
сначала проверяет, что ты на `main`, без незакоммиченных изменений и что
`HEAD` совпадает с `origin/main` (иначе падает с подсказкой `git push`), потом
по ssh делает на сервере `git fetch` + `git reset --hard origin/main`,
`docker compose up -d --build`, `docker image prune -f` и печатает `docker
compose ps`. Миграции применит сам api при старте, отдельного шага нет. Фронт
собирается в образе Caddy. Порядок всегда один: коммит → `git push` →
`scripts/deploy.sh`.

**`.env` живёт только на сервере** — `/opt/flatmatch/.env`, `chmod 600`. В git
его нет (`.gitignore`), а `git reset --hard` неотслеживаемые файлы не трогает,
так что выкатка его не заденет; `backups/` игнорируется так же. Меняются
переменные руками на месте:

```sh
ssh flatmatch
nano /opt/flatmatch/.env
cd /opt/flatmatch && docker compose up -d
```

На проде от локального `.env` отличаются `BOT_TOKEN` (боевой бот), `DOMAIN` и
`APP_URL` (`flatmatch.ru`), `POSTGRES_PASSWORD` (не дефолтный) и
`MODERATION_CHAT_ID`.

### Логи и здоровье

```sh
curl https://flatmatch.ru/healthz
ssh flatmatch 'cd /opt/flatmatch && docker compose logs -f api'
ssh flatmatch 'cd /opt/flatmatch && docker compose ps'
```

### Бэкапы

`scripts/backup.sh` приезжает на сервер вместе с кодом и запускается там: читает
`/opt/flatmatch/.env`, снимает `pg_dump` через `docker compose exec -T
postgres` и кладёт gzip в `/opt/flatmatch/backups/flatmatch-<дата>.sql.gz`,
удаляя всё старше семи дней. В кроне (`crontab -e` на сервере):

```
0 4 * * * /opt/flatmatch/scripts/backup.sh >> /var/log/flatmatch-backup.log 2>&1
```

Восстановление — из того же дампа, в ПУСТУЮ базу (дамп — plain SQL, поверх
живой схемы он упадёт на первом же объекте), поэтому сначала гасим тех, кто к
ней подключён:

```sh
docker compose stop api
docker compose exec -T postgres dropdb --force -U flatmatch flatmatch
docker compose exec -T postgres createdb -U flatmatch flatmatch
gunzip -c backups/flatmatch-2026-08-21.sql.gz \
  | docker compose exec -T postgres psql -U flatmatch -d flatmatch -v ON_ERROR_STOP=1
docker compose start api
```

### Что где хранится

- данные Postgres — том `postgres_data`;
- фото анкет и жилья — том `photos`;
- сертификаты Caddy — том `caddy_data`; не удаляй его без нужды, иначе на
  каждый передеплой будет запрашиваться новый сертификат и упрёшься в лимиты
  Let's Encrypt.

### Если машину поднимают заново

1. Домен A-записью на IP: Caddy выпишет сертификат сам, но только если домен
   уже резолвится.
2. `curl -fsSL https://get.docker.com | sh`.
3. ssh: публичный ключ `~/.ssh/flatmatch.pub` в `/root/.ssh/authorized_keys`;
   `/etc/ssh/sshd_config.d/port.conf` с двумя строками `Port 22` и
   `Port 2222`, `/etc/ssh/sshd_config.d/hardening.conf` с
   `PasswordAuthentication no`; `systemctl restart ssh` и проверить вход на
   2222 ДО того, как закрывать консоль провайдера.
4. `ufw allow 22,2222,80,443/tcp && ufw enable`.
5. Deploy-ключ: на сервере `ssh-keygen -t ed25519 -f /root/.ssh/flatmatch_deploy
   -N ""`, в `/root/.ssh/config` блок `Host github.com` / `IdentityFile
   /root/.ssh/flatmatch_deploy` / `IdentitiesOnly yes`; публичный ключ — с Мака
   `gh repo deploy-key add <файл.pub> --repo rococo4/flatmatch`; проверка
   `ssh -T git@github.com`. Затем `git clone git@github.com:rococo4/flatmatch.git
   /opt/flatmatch`, `.env` руками (шаблон — `.env.example`) и
   `docker compose up -d --build`. Дальше — только `scripts/deploy.sh`.
6. Крон бэкапа (строка выше) и адрес Mini App в BotFather — `https://<домен>`.

## Переменные окружения

| Переменная | По умолчанию | Зачем |
| --- | --- | --- |
| `BOT_TOKEN` | обязательна | Bot API и проверка подписи initData |
| `BOT_USERNAME` | `flatmatch_finder_bot` | Бот в ссылке «Поделиться карточкой» |
| `DATABASE_URL` | обязательна | Postgres |
| `APP_URL` | обязательна с ботом | HTTPS-адрес приложения для кнопок бота |
| `BOT_POLLING_ENABLED` | `true` | `false` — без бота и его сообщений |
| `MODERATION_CHAT_ID` | пусто | Чат модератора. Пусто — анкеты никто не проверит |
| `PUSH_TICK` | `5s` | Как часто разбирать очередь бота |
| `TMA_INITDATA_TTL` | `24h` | Сколько живёт вход |
| `PHOTO_DIR` | `./.data/photos` | Где лежат фото |
| `TELEGRAM_API_URL` | `https://api.telegram.org` | Заглушка на своей машине |
| `API_ADDR`, `LOG_LEVEL` | `:8080`, `info` | |
| `DOMAIN`, `POSTGRES_*` | `localhost`, `flatmatch` | Для compose |

`chat.id` своего чата покажет
`curl "https://api.telegram.org/bot$BOT_TOKEN/getUpdates"`, если сначала написать
боту.

## Ограничения

- Опрашивать бота может один процесс: второму с тем же токеном Telegram ответит
  409, и он остановится. Не запускай локально с боевым токеном.
- `cmd/devinitdata` подписывает вход за кого угодно. На сервере ему не место.
- Список станций (`api/internal/stations/stations.json`) правится руками: новую
  станцию добавь строкой с её округами.
