# Tonys kalender

Ölkalender för advent. Go-server utan beroenden; sidan är inbäddad i binären och `/api/calendar` lämnar bara ut öl för luckor vars datum har passerat (Europe/Stockholm).

## Köra

Varje push till `main` bygger `ghcr.io/nnajko/tonys-kalender:latest` (och `:sha-xxxxxxx`) via GitHub Actions.

På servern (repot är privat, så logga in mot GHCR en gång med en PAT som har `read:packages`):

```sh
echo <PAT> | docker login ghcr.io -u nnajko --password-stdin
cp .env.example .env   # TUNNEL_TOKEN, ADMIN_PASSWORD, SITE_PIN
docker compose pull && docker compose up -d
```

Uppdatera: `docker compose pull && docker compose up -d`. Lokalt: `docker compose up -d --build`.

Cloudflare Tunnel: public hostname → Service `HTTP`, URL `app:8080`. Utan tunnel: `COMPOSE_PROFILES=caddy` + `DOMAIN`.

## Miljövariabler

| Variabel | Standard | |
|---|---|---|
| `CALENDAR_YEAR` | `2026` | Vilket års december som låser upp luckorna |
| `SITE_PIN` | – | 4–8 siffror som krävs för att se kalendern. Länken `https://DOMÄN/#1234` loggar in direkt |
| `PORT` | `8080` | |
| `APP_PORT` | `8080` | Port på `127.0.0.1` på värden |
| `TUNNEL_TOKEN` | – | Cloudflare Tunnel-token |
| `ADMIN_PASSWORD` | – | Lösenord till `/admin` (valfritt användarnamn). Tomt = admin avstängd |
| `DATA_DIR` | `data` (`/data` i Docker) | Var betygen sparas |

Ölen ligger i SQLite (`/data/kalender.db`) och ändras i admin. `beers.go`/`facts.go` är bara startdata för en tom databas.

## Intro och musik

Första besöket visar ett fars dag-intro; knappen startar låten (`static/en-lucka-om-dagen.mp3`). Visa introt igen med `https://DOMÄN/#intro`.

## Backup

Appen skriver en konsistent kopia av databasen (`VACUUM INTO`) till `/data/backups` vid start och varje dygn och behåller 7 dagar där. Tjänsten `backup` kopierar ut dem till `./backups` och behåller `KEEP_DAYS` (30).

Återställ: `docker compose stop app`, kopiera en backup till volymen som `kalender.db` (ta bort `kalender.db-wal`/`-shm`), `docker compose start app`.

## Admin

Testdatum (låtsas att det är t.ex. 10 december) sätts under *Testdatum* i admin och gäller alla besökare; kalendern visar "Testläge" så länge det är på.

`https://DOMÄN/admin` – inloggning med lösenord (`ADMIN_PASSWORD`). Flytta öl mellan luckor, lägg till/redigera/ta bort öl (reserv för öl utan lucka) och återställ betyg. Betyg hör till ölet och följer med vid flytt.

## Topplista

Från julafton, när lucka 24 är öppnad, visas Tonys topplista under kalendern – alla öl sorterade efter betyg.

## Betyg

Betyg (0.0–5.0) och kommentarer sparas i SQLite i volymen `app_data` och går bara att sätta på öppnade luckor. Läs dem med:

```sh
curl -s https://DOMÄN/api/calendar | jq '.doors[] | select(.rating) | {day, name: .beer.name, rating}'
```

Den som har länken kan sätta betyg – det finns ingen inloggning.
