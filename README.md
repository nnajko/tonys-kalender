# Tonys kalender

Ölkalender för advent. Go-server utan beroenden; sidan är inbäddad i binären och `/api/calendar` lämnar bara ut öl för luckor vars datum har passerat (Europe/Stockholm).

## Köra (Cloudflare Tunnel)

1. Cloudflare Zero Trust → Networks → Tunnels → Create tunnel (Cloudflared). Kopiera token.
2. Public hostname: t.ex. `kalender.dindomän.se`, Service `HTTP`, URL `app:8080`.
3. På servern:

```sh
cp .env.example .env   # sätt TUNNEL_TOKEN och ADMIN_PASSWORD
docker compose up -d --build
```

Ingen portöppning behövs. Appen nås även lokalt på servern via `http://127.0.0.1:8080`.

Utan tunnel: sätt `COMPOSE_PROFILES=caddy` och `DOMAIN` i `.env`; Caddy tar då port 80/443 och hämtar certifikat själv.

## Miljövariabler

| Variabel | Standard | |
|---|---|---|
| `CALENDAR_YEAR` | `2026` | Vilket års december som låser upp luckorna |
| `FAKE_TODAY` | – | T.ex. `2026-12-10` för att testa (sätts i `.env`, aldrig på servern) |
| `PORT` | `8080` | |
| `APP_PORT` | `8080` | Port på `127.0.0.1` på värden |
| `TUNNEL_TOKEN` | – | Cloudflare Tunnel-token |
| `ADMIN_PASSWORD` | – | Lösenord till `/admin` (valfritt användarnamn). Tomt = admin avstängd |
| `DATA_DIR` | `data` (`/data` i Docker) | Var betygen sparas |

Ölen ändras i `beers.go`, faktarutorna i `facts.go`.

## Intro och musik

Första besöket visar ett fars dag-intro; knappen startar låten (`static/en-lucka-om-dagen.mp3`). Visa introt igen med `https://DOMÄN/#intro`.

## Backup

Tjänsten `backup` packar `/data` (betyg + ordning) till `./backups/kalender-<datum>.tar.gz` direkt vid start och sedan en gång per dygn, och rensar filer äldre än `KEEP_DAYS` (30). Filerna ägs av root.

Återställ: `docker compose stop app && docker run --rm -v tonys-kalender_app_data:/data -v ./backups:/b alpine tar -xzf /b/<fil> -C /data && docker compose start app`

## Admin

`https://DOMÄN/admin` – flytta öl mellan luckor och återställ betyg (enskilt eller alla). Ordningen sparas i `/data/order.json`. Betyg hör till ölet (art.nr), inte luckan, så de följer med vid flytt.

## Topplista

Från julafton, när lucka 24 är öppnad, visas Tonys topplista under kalendern – alla öl sorterade efter betyg.

## Betyg

Betyg (0.0–5.0) och kommentarer sparas i `/data/ratings.json` i volymen `app_data` och går bara att sätta på öppnade luckor. Läs dem med:

```sh
curl -s https://DOMÄN/api/calendar | jq '.doors[] | select(.rating) | {day, name: .beer.name, rating}'
```

Den som har länken kan sätta betyg – det finns ingen inloggning.
