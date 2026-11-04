package main

// seedBeer is the initial calendar, inserted into an empty database.
type seedBeer struct {
	Number  string  `json:"number"`
	Name    string  `json:"name"`
	Style   string  `json:"style"`
	Country string  `json:"country"`
	ABV     float64 `json:"abv"`
	Cl      float64 `json:"cl"`
	Color   string  `json:"color"`
	Text    string  `json:"text"`
	Fact    string  `json:"fact"`
}

var seedBeers = []seedBeer{
	{"1339503", "Freigeist Ur Gose", "Gose", "Tyskland", 5, 33, "#e8d68a",
		"Gose är en gammal tysk stil av syrlig veteöl med salt och koriander. Den här är lätt salt och kryddig, med citrus, kanel och örter.", ""},
	{"122035", "Nya Carnegie Kellerbier", "Kellerbier", "Sverige", 5.9, 33, "#e3b64c",
		"Ofiltrerad lager i frankisk stil, fyllig och lite grumlig. Smakar knäckebröd, honung och citrusskal.", ""},
	{"156303", "Hoegaarden", "Witbier", "Belgien", 4.9, 33, "#efe0a0",
		"Klassikern bland belgiska veteöl, bryggd med koriander och apelsinskal. Frisk, med citron och vetebröd.", ""},
	{"153532", "Paulaner Hefe-Weissbier", "Hefeweizen", "Tyskland", 5.5, 50, "#e9b448",
		"Bayersk veteöl från München med typiska jästtoner av banan och kryddnejlika, och dessutom aprikos.", ""},
	{"121135", "S:t Eriks Rabarber Sur", "Syrlig öl", "Sverige", 4.7, 33, "#e7a3a0",
		"Syrlig öl med rabarber från Stockholm. Frisk och fruktig, med inslag av grapefrukt.", ""},
	{"3058235", "Nya Carnegie Jack", "Session IPA", "Sverige", 4.5, 33, "#e2ad3c",
		"Mycket humle men låg alkoholhalt. Grapefrukt, mango och passionsfrukt.", ""},
	{"139403", "Bernard Amber Lager", "Polotmavý", "Tjeckien", 5, 33, "#b5652a",
		"Polotmavý betyder ”halvmörk”, en tjeckisk mellanstil mellan ljus och mörk lager. Maltig, med dadlar, farinsocker och choklad.", ""},
	{"168903", "Saison Dupont", "Saison", "Belgien", 6.5, 33, "#dda046",
		"Förebilden för stilen saison, som ursprungligen bryggdes på gårdar i Vallonien. Torr, kryddig och fruktig.", ""},
	{"1140503", "Fuller's ESB", "Extra special bitter", "England", 5.9, 33, "#a9551f",
		"Londonölet som definierade stilen Extra Special Bitter. Maltigt och balanserat, med knäck, fruktkaka och apelsinskal.", ""},
	{"1301234", "Poppels Pine IPA", "IPA", "Sverige", 6.5, 44, "#d99a2e",
		"IPA från Göteborg med tydlig beska och, som namnet antyder, toner av tallbarr. Därtill aprikos och mango.", ""},
	{"168503", "Timmermans Kriek", "Fruktlambic", "Belgien", 4, 25, "#8e1f2c",
		"Spontanjäst lambic med körsbär från ett av de äldsta lambicbryggerierna. Sötsyrlig, med en ton av bittermandel.", ""},
	{"1040934", "Jack's Abby Smoke & Dagger", "Rököl", "USA", 5.6, 47.3, "#2a1610",
		"Mörk rökt lager från ett amerikanskt bryggeri som bara gör lager. Rökig, med tobak, kakao och torkad frukt.", ""},
	{"3976434", "Stigbergets Albatross", "NEIPA", "Sverige", 7, 44, "#f0c35a",
		"Saftig NEIPA från ett av Sveriges mest hyllade IPA-bryggerier. Ananas, mango och grapefrukt.", ""},
	{"1329703", "Prinzen-Bock Weisse", "Weizenbock", "Tyskland", 7, 50, "#8a4a1e",
		"En starkare och fylligare veteöl. Banankaka, aprikosmarmelad och kryddnejlika, nästan som jul.", ""},
	{"8985803", "Köstritzer Schwarzbier", "Schwarzbier", "Tyskland", 4.8, 33, "#1f120c",
		"Tysk svart lager som ser tung ut men är lätt att dricka. Kavring, choklad och lite lakrits.", ""},
	{"149703", "Carnegie Porter", "Porter", "Sverige", 5.5, 33, "#1a0f0a",
		"Svensk klassiker som bryggts sedan 1830-talet. Rostad, med mörk choklad, kaffe och lakrits.", ""},
	{"1068603", "Cuvée des Jacobins", "Flamländsk röd", "Belgien", 5.5, 33, "#6e2418",
		"Flamländsk röd ale lagrad på ekfat. Mycket syrlig och vinös, med körsbär, torkad frukt och toner av balsamvinäger.", ""},
	{"1144735", "Innis & Gunn The Original", "Fatlagrad strong ale", "Skottland", 6.6, 33, "#b8702a",
		"Ale lagrad på ek, med söta toner av smörkola, vanilj och apelsin.", ""},
	{"1342735", "Oppigårds Vinterglöd", "Julöl, dunkel", "Sverige", 5, 33, "#4a2312",
		"Julöl från Hedemora i Dalarna. Mörk och maltig, med knäckebröd, nötter, pomerans och kakao.", ""},
	{"165403", "Duvel", "Belgisk stark ljus ale", "Belgien", 8.5, 33, "#f1d06a",
		"Namnet betyder ”djävul”, eftersom den är mycket starkare än den ser ut. Ljus, torr och fräsch, med citron, honung och örter.", ""},
	{"158903", "Ayinger Celebrator", "Dubbelbock", "Tyskland", 6.7, 33, "#3a1a0e",
		"Bayersk klassiker som känns igen på den lilla getfiguren på flaskan. Fruktkaka, mörk sirap, kaffe och nötter.", ""},
	{"165103", "Chimay Blå", "Mörk stark belgisk ale", "Belgien", 9, 33, "#4a2416",
		"Trappistöl bryggt i klostret Scourmont. Mörk, stark och komplex, med torkad frukt, muscovadosocker och choklad.", ""},
	{"3028503", "Poppels Russian Imperial Stout", "Imperial stout", "Sverige", 9.5, 33, "#120a07",
		"Kraftig, svart och rostad. Kaffe, mörk choklad, dadlar och lakrits.", ""},
	{"1345935", "Aass Juleøl Vellagret", "Julöl, old ale", "Norge", 9, 33, "#6a3214",
		"Lagrat julöl från Aass, Norges äldsta bryggeri sedan 1834. Fylligt, med fikon, choklad, kanel och pomerans.", ""},
}
