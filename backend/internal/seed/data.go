package seed

// gameSeed is one game in the demo catalog. Titles are real games (facts);
// descriptions are our own short summaries; cover art is generated from cover_hue.
type gameSeed struct {
	Title     string
	Genre     string
	Publisher string
	Release   string // YYYY-MM-DD
	MSRP      int    // list price in cents, used as the "original price" for deals
	Platforms []string
	Desc      string
}

var games = []gameSeed{
	{"Elden Ring", "RPG", "Bandai Namco", "2022-02-25", 5999, []string{"pc", "playstation", "xbox"}, "An open-world action RPG across the Lands Between, built around tough fights and free exploration."},
	{"Cyberpunk 2077", "RPG", "CD Projekt", "2020-12-10", 4999, []string{"pc", "playstation", "xbox"}, "A first-person RPG set in Night City, a neon megacity run by corporations and gangs."},
	{"The Witcher 3: Wild Hunt", "RPG", "CD Projekt", "2015-05-19", 2999, []string{"pc", "playstation", "xbox", "nintendo"}, "Monster hunter Geralt searches a war-torn continent for his adopted daughter."},
	{"Red Dead Redemption 2", "Action", "Rockstar Games", "2018-10-26", 5999, []string{"pc", "playstation", "xbox"}, "An outlaw gang on the run at the end of the American frontier era."},
	{"Grand Theft Auto V", "Action", "Rockstar Games", "2013-09-17", 2999, []string{"pc", "playstation", "xbox"}, "Three criminals pull off heists across the sprawling city of Los Santos."},
	{"Baldur's Gate 3", "RPG", "Larian Studios", "2023-08-03", 5999, []string{"pc", "playstation", "xbox"}, "A party-based RPG with turn-based combat and choices that reshape the story."},
	{"Hogwarts Legacy", "Action RPG", "Warner Bros. Games", "2023-02-10", 5999, []string{"pc", "playstation", "xbox", "nintendo"}, "Play a student at a school of magic in the 1800s and explore its castle and grounds."},
	{"Minecraft", "Sandbox", "Mojang Studios", "2011-11-18", 2999, []string{"pc", "playstation", "xbox", "nintendo"}, "Build, mine and survive in endless block worlds, alone or with friends."},
	{"Stardew Valley", "Simulation", "ConcernedApe", "2016-02-26", 1399, []string{"pc", "playstation", "xbox", "nintendo"}, "Restore an old farm, grow crops and get to know a small country town."},
	{"Hollow Knight", "Metroidvania", "Team Cherry", "2017-02-24", 1499, []string{"pc", "playstation", "xbox", "nintendo"}, "A hand-drawn action adventure through a vast ruined kingdom of insects."},
	{"Hades", "Roguelike", "Supergiant Games", "2020-09-17", 2499, []string{"pc", "playstation", "xbox", "nintendo"}, "Fight your way out of the underworld in a fast roguelike with a strong story."},
	{"The Legend of Zelda: Tears of the Kingdom", "Adventure", "Nintendo", "2023-05-12", 6999, []string{"nintendo"}, "Explore the skies and lands of Hyrule and build machines to solve problems your way."},
	{"The Legend of Zelda: Breath of the Wild", "Adventure", "Nintendo", "2017-03-03", 5999, []string{"nintendo"}, "Wake up in a ruined Hyrule and explore a huge open world at your own pace."},
	{"Super Mario Odyssey", "Platformer", "Nintendo", "2017-10-27", 4999, []string{"nintendo"}, "Mario travels between colourful kingdoms with the help of his living hat."},
	{"Mario Kart 8 Deluxe", "Racing", "Nintendo", "2017-04-28", 4999, []string{"nintendo"}, "Kart racing with items, dozens of tracks and local or online multiplayer."},
	{"Animal Crossing: New Horizons", "Simulation", "Nintendo", "2020-03-20", 4999, []string{"nintendo"}, "Move to a deserted island and shape it into a home with your animal neighbours."},
	{"God of War Ragnarok", "Action", "Sony Interactive Entertainment", "2022-11-09", 6999, []string{"playstation", "pc"}, "Kratos and Atreus journey through the Nine Realms as the end of the world nears."},
	{"Marvel's Spider-Man 2", "Action", "Sony Interactive Entertainment", "2023-10-20", 6999, []string{"playstation", "pc"}, "Swing across New York as two Spider-Men facing new and old enemies."},
	{"Horizon Forbidden West", "Action RPG", "Sony Interactive Entertainment", "2022-02-18", 5999, []string{"playstation", "pc"}, "Aloy heads west into a land of dangerous machines and rival tribes."},
	{"Ghost of Tsushima", "Action", "Sony Interactive Entertainment", "2020-07-17", 5999, []string{"playstation", "pc"}, "A samurai fights to free his island during the 13th-century invasion of Japan."},
	{"Starfield", "RPG", "Bethesda Softworks", "2023-09-06", 6999, []string{"pc", "xbox"}, "A space RPG where you explore planets, build ships and join factions."},
	{"Forza Horizon 5", "Racing", "Xbox Game Studios", "2021-11-09", 5999, []string{"pc", "xbox", "playstation"}, "Open-world racing festival across varied Mexican landscapes."},
	{"Sea of Thieves", "Adventure", "Xbox Game Studios", "2018-03-20", 3999, []string{"pc", "xbox", "playstation"}, "Crew a pirate ship with friends, hunt treasure and battle other players."},
	{"EA Sports FC 25", "Sports", "Electronic Arts", "2024-09-27", 6999, []string{"pc", "playstation", "xbox", "nintendo"}, "Club football with real leagues, career mode and Ultimate Team."},
	{"Call of Duty: Black Ops 6", "Shooter", "Activision", "2024-10-25", 6999, []string{"pc", "playstation", "xbox"}, "A spy thriller campaign set in the early 1990s plus multiplayer and Zombies."},
	{"Diablo IV", "Action RPG", "Blizzard Entertainment", "2023-06-06", 6999, []string{"pc", "playstation", "xbox"}, "Hack-and-slash through a dark open world in the fight against Lilith."},
	{"Assassin's Creed Mirage", "Action", "Ubisoft", "2023-10-05", 4999, []string{"pc", "playstation", "xbox"}, "A stealth-focused adventure through ninth-century Baghdad."},
	{"Resident Evil 4", "Horror", "Capcom", "2023-03-24", 3999, []string{"pc", "playstation", "xbox"}, "A remake of the survival horror classic about a rescue mission in rural Spain."},
	{"Monster Hunter: World", "Action RPG", "Capcom", "2018-01-26", 2999, []string{"pc", "playstation", "xbox"}, "Track and hunt giant monsters, then craft better gear from what you carve."},
	{"Street Fighter 6", "Fighting", "Capcom", "2023-06-02", 5999, []string{"pc", "playstation", "xbox"}, "The fighting series returns with new controls, a story mode and online play."},
	{"It Takes Two", "Co-op Adventure", "Electronic Arts", "2021-03-26", 3999, []string{"pc", "playstation", "xbox", "nintendo"}, "A co-op only adventure about a couple turned into dolls who must work together."},
	{"Sekiro: Shadows Die Twice", "Action", "Activision", "2019-03-22", 5999, []string{"pc", "playstation", "xbox"}, "A shinobi seeks revenge in a demanding sword-fighting adventure."},
	{"Dark Souls III", "RPG", "Bandai Namco", "2016-04-12", 5999, []string{"pc", "playstation", "xbox"}, "A punishing action RPG set in a dying kingdom of fading fire."},
	{"Cities: Skylines II", "Strategy", "Paradox Interactive", "2023-10-24", 4999, []string{"pc"}, "Plan roads, zones and services to grow a city from a village to a metropolis."},
	{"Civilization VI", "Strategy", "2K", "2016-10-21", 5999, []string{"pc", "playstation", "xbox", "nintendo"}, "Turn-based strategy: lead a civilization from the stone age to the space age."},
	{"Terraria", "Sandbox", "Re-Logic", "2011-05-16", 999, []string{"pc", "playstation", "xbox", "nintendo"}, "Dig, build and fight in a 2D sandbox packed with bosses and items."},
	{"Celeste", "Platformer", "Maddy Makes Games", "2018-01-25", 1999, []string{"pc", "playstation", "xbox", "nintendo"}, "A precise platformer about climbing a mountain and facing your own anxiety."},
	{"Palworld", "Survival", "Pocketpair", "2024-01-19", 2999, []string{"pc", "xbox"}, "Catch creatures, build a base and survive in a large open world."},
	{"Black Myth: Wukong", "Action RPG", "Game Science", "2024-08-20", 5999, []string{"pc", "playstation"}, "An action RPG inspired by Journey to the West, starring the Destined One."},
	{"Helldivers 2", "Shooter", "Sony Interactive Entertainment", "2024-02-08", 3999, []string{"pc", "playstation", "xbox"}, "Four-player co-op shooter where squads fight bugs and robots for Super Earth."},
}

var sellers = []struct {
	Name   string
	Rating float64
}{
	{"PixelVault", 4.9},
	{"GameHarbor", 4.7},
	{"KeyKing", 4.5},
	{"NordicCodes", 4.8},
	{"LootLane", 4.2},
	{"BalticKeys", 4.6},
}

var banners = []struct {
	Title, Subtitle, CTA, Link string
	Hue                        int
}{
	{"Winter Sale is live", "Up to 60% off top games from trusted sellers.", "Shop deals", "/store?sort=price_asc", 268},
	{"Nintendo picks", "Zelda, Mario and more for your Switch.", "Browse Nintendo", "/store?platform=nintendo", 0},
	{"New on PC", "The latest releases, delivered as instant keys.", "See new games", "/store?platform=pc&sort=newest", 200},
}

var regions = []string{"global", "europe", "north_america", "united_kingdom"}

// activationFor says where the key is redeemed (Steam, PSN, ...).
func activationFor(platform, publisher string) string {
	switch platform {
	case "playstation":
		return "PlayStation Network"
	case "xbox":
		return "Xbox Live"
	case "nintendo":
		return "Nintendo eShop"
	}
	switch publisher {
	case "Ubisoft":
		return "Ubisoft Connect"
	case "Electronic Arts":
		return "EA app"
	case "Blizzard Entertainment":
		return "Battle.net"
	}
	return "Steam"
}
