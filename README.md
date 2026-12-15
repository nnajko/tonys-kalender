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
| `GEMINI_API_KEY` | – | Nyckel till Gemini för ölprofilen. Tomt = ingen profil |
| `GEMINI_MODEL` | `gemini-3.8-flash` | Vilken Gemini-modell som skriver profilen |
| `DATA_DIR` | `data` (`/data` i Docker) | Var betygen sparas |

Ölen ligger i SQLite (`/data/kalender.db`) och ändras i admin. `beers.go`/`facts.go` är bara startdata för en tom databas.

## Intro och musik

Första besöket visar ett fars dag-intro; knappen startar låten (`static/en-lucka-om-dagen.mp3`, text i `static/lattext.txt`). Del 2 med barnbarnen (`static/en-lucka-om-dagen-barn.mp3`, `static/lattext-barn.txt`) väljs i textrutan och spelas efter del 1 i slutet av provningen på tv:n. Karaoketiderna klockas för varje låt under *Karaoke* i admin. Visa introt igen med `https://DOMÄN/#intro`.

## Backup

Appen skriver en konsistent kopia av databasen (`VACUUM INTO`) till `/data/backups` vid start och varje dygn och behåller 7 dagar där. Tjänsten `backup` kopierar ut dem till `./backups` och behåller `KEEP_DAYS` (30).

Återställ: `docker compose stop app`, kopiera en backup till volymen som `kalender.db` (ta bort `kalender.db-wal`/`-shm`), `docker compose start app`.

## Länkar

- `https://DOMÄN/#1234` loggar in med PIN-koden.
- `https://DOMÄN/#lucka-7` öppnar lucka 7 direkt (om den är öppen), utan fars dag-intro och musik.
- `https://DOMÄN/#1234-lucka-7` gör båda. Det är vad QR-koderna på tv:n länkar till.
- `https://DOMÄN/provning#1234` loggar in tv:n direkt.

## Provsmakning på tv:n

`/provning` visar ett öl i taget med en QR-kod som gästerna skannar för att betygsätta just den luckan (knappen *QR* döljer den; koden innehåller PIN-koden). Topplistan fryses när avslöjandet börjar, så betyg som kommer in under nedräkningen inte flyttar om den; backa till *Topplistan* för att ta med dem. Öl med samma snittbetyg (en decimal) delar plats.

## Admin

`https://DOMÄN/admin` – inloggning med lösenord (`ADMIN_PASSWORD`). Flytta öl mellan luckor (dra ett öl till en annan lucka för att byta plats på dem), lägg till/redigera/ta bort öl (reserv för öl utan lucka) och återställ betyg. Betyg hör till ölet och följer med vid flytt. Att byta öl i en lucka som redan är öppen kräver ett extra tryck.

Personer kan byta namn eller slås ihop (betygen flyttas, och där båda betygsatt samma öl behålls det senaste). Under *Exportera* finns alla betyg som CSV (öppnas direkt i svenska Excel) eller JSON, och topplistan som en sida att skriva ut. Att radera alla betyg kräver att man skriver RADERA.

Testdatum (låtsas att det är t.ex. 10 december) sätts under *Testdatum* i admin och gäller bara webbläsare där man är inloggad som admin; Tony och andra besökare ser alltid riktigt datum. Kalendern visar "Testläge" så länge det är på.

## Topplista

Från julafton, när lucka 24 är öppnad, visas Tonys topplista under kalendern – alla öl sorterade efter betyg.

## Frågesport

Efter varje öl på tv:n kommer en allmänbildningsfråga med fyra alternativ; ni svarar högt och nästa tryck visar rätt svar och en förklaring (knappen *Frågor* stänger av dem). Frågorna till kalenderns 24 öl finns i `quizseed.go` och läggs in en gång när databasen uppgraderas. Under *Frågesport* i admin går de att läsa, ändra, skriva och ta bort, och Gemini kan skriva frågor till öl som saknar en. Frågan till en lucka skickas med ölet när luckan har öppnats.

## Ölprofil

När alla 24 luckor har minst ett betyg kan admin trycka på *Skapa ölprofil*. Gemini (Interactions API, `store: false`) läser öl, betyg, kommentarer och namn och skriver Tonys smakprofil med vad han gillar och inte gillar, korta profiler för resten av familjen, tre öl till nästa års kalender och en slutdom. Profilen sparas i databasen, så tv:n inte behöver nätet på julafton, och kan skapas om eller tas bort. Den visas på tv:n efter topplistan och i kalendern under topplistan, aldrig före julafton.

*Testa med slumpade betyg* skickar påhittade betyg och kommentarer till Gemini och visar resultatet i admin. Det fungerar innan alla luckor har betyg, rör inte databasen och syns inte för någon annan; bra för att se att nyckeln fungerar.

## Betyg

Betyg (0.0–5.0) och kommentarer sparas i SQLite i volymen `app_data` och går bara att sätta på öppnade luckor. Läs dem med:

```sh
curl -s https://DOMÄN/api/calendar | jq '.doors[] | select(.rating) | {day, name: .beer.name, rating}'
```

Den som har länken kan sätta betyg – det finns ingen inloggning. Stängs en lucka med osparade ändringar sparas de automatiskt; betyget räknas först när reglaget har rörts.
