package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// seedQuiz holds the tasting questions written for the original calendar, keyed by beer name.
// The right answer is always listed first; options are shuffled when stored.
var seedQuiz = map[string]quizQ{
	"Freigeist Ur Gose": {
		Question:    "Gose kommer från Goslar, men vilken tysk stad gjorde det till sitt eget öl, med gosekrogar än i dag?",
		Options:     []string{"Leipzig", "Hamburg", "Köln", "Dresden"},
		Explanation: "Leipzig. Där blev gose så populärt att staden fick egna ”Gosenschenken”, och några finns kvar än i dag.",
	},
	"Nya Carnegie Kellerbier": {
		Question:    "Kellerbier kommer från Franken. I vilket tyskt förbundsland ligger det mesta av Franken i dag?",
		Options:     []string{"Bayern", "Thüringen", "Hessen", "Baden-Württemberg"},
		Explanation: "Bayern. Franken är norra Bayern, med städer som Nürnberg, Würzburg och Bamberg, och Oberfranken har fler bryggerier per invånare än nästan någon annan region i världen.",
	},
	"Hoegaarden": {
		Question:    "Witbier kryddas med skal av bittra apelsiner. En klassisk sort har fått sitt namn efter en karibisk ö. Vilken?",
		Options:     []string{"Curaçao", "Jamaica", "Kuba", "Barbados"},
		Explanation: "Curaçao. Apelsinen därifrån är för bitter för att äta, men skalet används både i witbier och i likören Blue Curaçao.",
	},
	"Paulaner Hefe-Weissbier": {
		Question:    "Den bayerska renhetslagen, Reinheitsgebot, sa att öl bara fick innehålla vatten, kornmalt och humle. Vilket år kom den?",
		Options:     []string{"1516", "1648", "1789", "1871"},
		Explanation: "1516. Jästen fanns inte med, eftersom ingen visste att den fanns, och veteöl fick länge bara bryggas med särskilt tillstånd från hertigen.",
	},
	"S:t Eriks Rabarber Sur": {
		Question:    "S:t Erik är Stockholms skyddshelgon. Var finns han avbildad?",
		Options:     []string{"I Stockholms stadsvapen", "I Sveriges riksvapen", "På den gamla tjugokronorssedeln", "I Göteborgs stadsvapen"},
		Explanation: "I Stockholms stadsvapen, där hans krönta huvud syns. Kung Erik den helige dog 1160 och hans kvarlevor vilar i Uppsala domkyrka.",
	},
	"Nya Carnegie Jack": {
		Question:    "Jack är en session IPA. Vad står IPA för?",
		Options:     []string{"India Pale Ale", "International Pale Ale", "Irish Pale Ale", "Imperial Porter Ale"},
		Explanation: "India Pale Ale. Enligt den vanliga berättelsen bryggdes ljus ale med extra humle i England på 1800-talet för att klara sjöresan till Indien.",
	},
	"Bernard Amber Lager": {
		Question:    "Världens första ljusa lager, pilsnern, bryggdes 1842 i en tjeckisk stad. Vilken?",
		Options:     []string{"Plzeň", "Prag", "Brno", "České Budějovice"},
		Explanation: "Plzeň, Pilsen på tyska, där den bayerske bryggmästaren Josef Groll bryggde den första pilsnern. České Budějovice heter Budweis på tyska och gav namn åt Budweiser.",
	},
	"Saison Dupont": {
		Question:    "Saison kommer från Vallonien i Belgien. Vilket språk talas främst där?",
		Options:     []string{"Franska", "Nederländska", "Tyska", "Luxemburgiska"},
		Explanation: "Franska. Belgien har tre officiella språk: nederländska i Flandern i norr, franska i Vallonien i söder och tyska i en liten del i öster.",
	},
	"Fuller's ESB": {
		Question:    "Fuller's bryggeri ligger i Chiswick vid Themsen. Vilken årlig tävling passerar precis utanför?",
		Options:     []string{"Roddtävlingen mellan Oxford och Cambridge", "London Marathon", "Wimbledon", "Tour de France"},
		Explanation: "The Boat Race, som roddats mellan Oxford och Cambridge sedan 1829. Banan går från Putney till Mortlake och passerar Chiswick på vägen.",
	},
	"Poppels Pine IPA": {
		Question:    "Poppels kommer från Göteborgstrakten. Vilken kung grundade Göteborg 1621?",
		Options:     []string{"Gustav II Adolf", "Gustav Vasa", "Karl XI", "Erik XIV"},
		Explanation: "Gustav II Adolf. Han tog hjälp av holländare, och det är därför Göteborg har kanaler.",
	},
	"Timmermans Kriek": {
		Question:    "Lambic bryggs traditionellt bara i trakterna kring en europeisk huvudstad. Vilken?",
		Options:     []string{"Bryssel", "Amsterdam", "Paris", "Luxemburg"},
		Explanation: "Bryssel. Lambic bryggs i Pajottenland och Zennedalen sydväst om staden, och ”kriek” betyder körsbär på flamländska.",
	},
	"Jack's Abby Smoke & Dagger": {
		Question:    "Jack's Abby ligger i delstaten Massachusetts. Vilken är delstatens huvudstad?",
		Options:     []string{"Boston", "Springfield", "Hartford", "Albany"},
		Explanation: "Boston, där tebjudningen 1773, Boston Tea Party, blev en av gnistorna till den amerikanska revolutionen.",
	},
	"Stigbergets Albatross": {
		Question:    "NEIPA står för New England IPA. Hur många delstater räknas till New England?",
		Options:     []string{"Sex", "Fyra", "Nio", "Tretton"},
		Explanation: "Sex: Maine, New Hampshire, Vermont, Massachusetts, Rhode Island och Connecticut.",
	},
	"Prinzen-Bock Weisse": {
		Question:    "Tysk veteöl doftar ofta banan och kryddnejlika. Var kommer de dofterna ifrån?",
		Options:     []string{"Från jästen", "Från tillsatt frukt och kryddor", "Från humlen", "Från vetet"},
		Explanation: "Från jästen. Den särskilda veteölsjästen bildar ämnen som luktar banan och kryddnejlika, så ingen frukt eller krydda behövs.",
	},
	"Köstritzer Schwarzbier": {
		Question:    "Goethe ska ha druckit Köstritzer. Vilket är hans mest kända verk, där en man säljer sin själ till djävulen?",
		Options:     []string{"Faust", "Wilhelm Tell", "Peer Gynt", "Don Quijote"},
		Explanation: "Faust, som Goethe arbetade på i nästan sextio år. Wilhelm Tell skrev Schiller och Peer Gynt Ibsen.",
	},
	"Carnegie Porter": {
		Question:    "Porter och stout är nära släkt. Vilket irländskt bryggeri gjorde stout världskänt?",
		Options:     []string{"Guinness", "Heineken", "Carlsberg", "Stella Artois"},
		Explanation: "Guinness. Arthur Guinness skrev 1759 under ett hyresavtal på 9 000 år för bryggeriet vid St. James's Gate i Dublin, och bryggeriet gjorde porter innan stouten tog över.",
	},
	"Cuvée des Jacobins": {
		Question:    "Ölet har toner av balsamvinäger. Från vilken italiensk stad kommer den klassiska balsamvinägern?",
		Options:     []string{"Modena", "Parma", "Neapel", "Florens"},
		Explanation: "Modena. Den traditionella balsamvinägern därifrån lagras i träfat i minst tolv år, ungefär som flamländsk röd ale mognar på ek.",
	},
	"Innis & Gunn The Original": {
		Question:    "Skotsk whisky måste enligt lag lagras på ekfat i minst hur många år?",
		Options:     []string{"Tre", "Ett", "Fem", "Tio"},
		Explanation: "Tre år. Siffran på flaskan, till exempel 12, anger åldern på den yngsta whiskyn i flaskan.",
	},
	"Oppigårds Vinterglöd": {
		Question:    "Oppigårds ligger i Dalarna, där Vasaloppet åks. Mellan vilka orter går det?",
		Options:     []string{"Sälen och Mora", "Falun och Mora", "Rättvik och Leksand", "Idre och Sälen"},
		Explanation: "Från Berga by i Sälen till Mora, 90 kilometer, till minne av Gustav Vasas flykt undan danskarna på 1520-talet. Det första loppet åktes 1922.",
	},
	"Duvel": {
		Question:    "Bryggeriet som gör Duvel ligger nära Antwerpen. Vad är Antwerpen världsberömt för att handla med?",
		Options:     []string{"Diamanter", "Tulpaner", "Te", "Silke"},
		Explanation: "Diamanter. En stor del av världens råa diamanter har passerat genom diamantkvarteret vid Antwerpens centralstation.",
	},
	"Ayinger Celebrator": {
		Question:    "Ayinger kommer från trakten kring München. Oktoberfest började 1810 som en fest för vad?",
		Options:     []string{"Ett kungligt bröllop", "Skörden", "Freden efter Napoleonkrigen", "En ny ölskatt"},
		Explanation: "Kronprins Ludwigs bröllop med prinsessan Therese. Festplatsen Theresienwiese är uppkallad efter henne.",
	},
	"Chimay Blå": {
		Question:    "Chimay bryggs av trappistmunkar. Vems klosterregel lever trappisterna efter?",
		Options:     []string{"Benedikts", "Franciskus", "Augustinus", "Ignatius av Loyolas"},
		Explanation: "Benedikts regel, ”ora et labora”, be och arbeta. Bryggandet räknas som en del av arbetet.",
	},
	"Poppels Russian Imperial Stout": {
		Question:    "Vad gör att en stout blir nästan svart?",
		Options:     []string{"Rostad malt", "Tillsatt kaffe", "Lakrits", "Karamellfärg"},
		Explanation: "Rostad malt eller rostat korn, som rostas ungefär som kaffebönor. Därifrån kommer också smakerna av kaffe och choklad.",
	},
	"Aass Juleøl Vellagret": {
		Question:    "I december dricker svenskarna mer julmust än en annan världsberömd läsk. Vilken?",
		Options:     []string{"Coca-Cola", "Pepsi", "Fanta", "Sprite"},
		Explanation: "Coca-Cola. Julmust säljs i ungefär 45 miljoner liter om året, det mesta kring jul, och slår då Coca-Cola i Sverige.",
	},
}

// migrateV5 shortens the first gose question, which was too long for the TV, unless it has been edited.
func migrateV5(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "UPDATE quiz SET question = ? WHERE question = ?",
		seedQuiz["Freigeist Ur Gose"].Question,
		"Gose kommer från Goslar men blev under 1700- och 1800-talen en annan tysk stads eget öl, där det fortfarande finns gosekrogar. Vilken stad?")
	return err
}

// seedQuizFor stores the written questions for the beers in the database that have none.
// It runs once, as part of the migration that creates the quiz table.
func seedQuizFor(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, name FROM beers")
	if err != nil {
		return err
	}
	type beer struct {
		id   int64
		name string
	}
	var beers []beer
	for rows.Next() {
		var b beer
		if err := rows.Scan(&b.id, &b.name); err != nil {
			rows.Close()
			return err
		}
		beers = append(beers, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	byName := map[string]quizQ{}
	for name, q := range seedQuiz {
		byName[strings.ToLower(name)] = q
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, b := range beers {
		q, ok := byName[strings.ToLower(strings.TrimSpace(b.name))]
		if !ok {
			continue
		}
		q.Options = append([]string(nil), q.Options...)
		q.shuffle()
		opts, err := json.Marshal(q.Options)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO quiz (beer_id, question, options, answer, explanation, updated) VALUES (?,?,?,?,?,?)`,
			b.id, q.Question, string(opts), q.Answer, q.Explanation, now); err != nil {
			return err
		}
	}
	return nil
}
