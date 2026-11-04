package main

// Keyed by position in the default order (beers slice).
var facts = map[int]string{
	1:  "Gose har fått sitt namn efter floden Gose i Goslar i Niedersachsen. Stilen var nästan utdöd under 1900-talet innan den väcktes till liv igen.",
	2:  "”Keller” betyder källare. I Franken serverades ölet direkt från lagringskällarna, och ölträdgårdarna byggdes ofta ovanpå dem så att ölet hölls kallt.",
	3:  "Witbier dog ut i Belgien på 1950-talet. 1966 började mjölkbudet Pierre Celis brygga det igen i byn Hoegaarden, och det blev Hoegaarden.",
	4:  "Paulaner har fått sitt namn efter paulanermunkarna som bryggde öl i München redan på 1600-talet. Bryggeriet är ett av de sex som får servera på Oktoberfest.",
	5:  "Rabarber är botaniskt sett en grönsak, men 1947 beslutade en domstol i New York att den skulle räknas som frukt i tullsammanhang.",
	6:  "Nya Carnegiebryggeriet i Hammarby sjöstad startades 2014 som ett samarbete mellan Carlsberg Sverige och Brooklyn Brewery från New York.",
	7:  "Bryggeriet i Humpolec var statsägt under kommunisttiden. 1991 köptes det av Stanislav Bernard och två kompanjoner, och sedan dess bär det hans namn.",
	8:  "Saison bryggdes på vintern och dracks på sommaren av säsongsarbetarna, ”saisonniers”, på gårdarna i Vallonien. Enligt traditionen fick de flera liter om dagen.",
	9:  "ESB lanserades 1971 på Griffin Brewery i Chiswick i London. Det blev så inflytelserikt att namnet blev en egen ölstil.",
	10: "Barr i öl är ingen ny idé. James Cook lät brygga granöl ombord på sina skepp på 1700-talet för att motverka skörbjugg.",
	11: "Lambic jäser spontant med vilda jästsvampar och bakterier från luften. Traditionellt bryggs den bara under den kalla delen av året, ungefär oktober till april.",
	12: "Innan moderna maltkölnor fanns torkades malt ofta över öppen eld, så mycket öl smakade rök. I Bamberg i Tyskland har man aldrig slutat brygga på det sättet.",
	13: "Vandringsalbatrossen har det största vingspannet av alla nu levande fåglar, upp till cirka 3,5 meter.",
	14: "Ordet ”bock” kommer från staden Einbeck. På bayersk dialekt blev ”Einbeck” till ”ein Bock”, ”en bock”, och därför har bocköl ofta en get på etiketten.",
	15: "Enligt legenden drack Goethe Köstritzer schwarzbier när han var sjuk och inte orkade äta.",
	16: "Porter har troligen fått sitt namn efter bärarna, ”porters”, i 1700-talets London, som drack mycket av det mörka ölet. Bryggeriet i Göteborg grundades av skotten David Carnegie.",
	17: "Flamländsk röd ale lagras länge i stora ekfat och kallas ibland ”Belgiens bourgogne” för sin vinliknande smak.",
	18: "The Original kom till av en slump. Ett whiskydestilleri ville smaksätta sina fat med öl och hällde bort ölet efteråt, tills arbetarna upptäckte hur gott det var.",
	19: "Hedemora fick stadsrättigheter redan 1446 och är Dalarnas äldsta stad.",
	20: "Namnet kommer från 1920-talet, då en bybo smakade ölet och kallade det ”nen echten duvel”, en riktig djävul. Duvelglasen har ett ingraverat D i botten som skapar en jämn ström av bubblor.",
	21: "Många tyska dubbelbockar har namn som slutar på -ator, som Celebrator, som en hyllning till Salvator, det dubbelbockar som paulanermunkarna drack under fastan.",
	22: "Ett trappistöl måste bryggas inom klostrets murar och under munkarnas överinseende, och vinsten ska gå till klostret eller välgörenhet. Chimay gör också ost.",
	23: "Russian imperial stout bryggdes i London för export till det ryska hovet. Ölet gjordes extra starkt för att klara resan över Östersjön, och Katarina den stora ska ha varit förtjust i det.",
	24: "Enligt de gamla norska landskapslagarna var bönderna skyldiga att brygga julöl, och den som inte gjorde det kunde få böta. Aass uttalas för övrigt ”Os”.",
}

func init() {
	for i := range beers {
		beers[i].Fact = facts[i+1]
	}
}
