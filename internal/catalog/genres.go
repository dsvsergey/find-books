package catalog

import "findbooks/internal/i18n"

// genres names the FB2 genre codes met in real libraries: English, Ukrainian.
var genres = map[string][2]string{
	"sf":                 {"Science fiction", "Наукова фантастика"},
	"sf_action":          {"Action SF", "Бойова фантастика"},
	"sf_fantasy":         {"Fantasy", "Фентезі"},
	"sf_space":           {"Space SF", "Космічна фантастика"},
	"sf_social":          {"Social SF", "Соціальна фантастика"},
	"sf_heroic":          {"Heroic SF", "Героїчна фантастика"},
	"sf_humor":           {"Humorous SF", "Гумористична фантастика"},
	"child_sf":           {"Children's SF", "Дитяча фантастика"},
	"network_literature": {"Web fiction", "Мережева література"},
	"prose_classic":      {"Classic prose", "Класична проза"},
	"sf_history":         {"Alternate history", "Альтернативна історія"},
	"nonf_publicism":     {"Essays", "Публіцистика"},
	"popadancy":          {"Isekai", "Попаданці"},
	"popadanec":          {"Isekai", "Попаданці"},
	"adventure":          {"Adventure", "Пригоди"},
	"sf_cyberpunk":       {"Cyberpunk", "Кіберпанк"},
	"sf_etc":             {"Other SF", "Інша фантастика"},
	"sf_detective":       {"SF detective", "Детективна фантастика"},
	"prose_contemporary": {"Contemporary prose", "Сучасна проза"},
	"fantasy_fight":      {"Combat fantasy", "Бойове фентезі"},
	"prose_rus_classic":  {"Russian classics", "Російська класика"},
	"sf_epic":            {"Epic SF", "Епічна фантастика"},
	"sf_horror":          {"Horror", "Жахи"},
	"foreign_sf":         {"Foreign SF", "Зарубіжна фантастика"},
	"child_adv":          {"Children's adventure", "Дитячі пригоди"},
	"sf_litrpg":          {"LitRPG", "ЛітРПГ"},
	"litrpg":             {"LitRPG", "ЛітРПГ"},
	"humor_prose":        {"Humorous prose", "Гумористична проза"},
	"humor":              {"Humor", "Гумор"},
	"det_action":         {"Action detective", "Бойовик"},
	"adv_history":        {"Historical adventure", "Історичні пригоди"},
	"sci_history":        {"History", "Історія"},
	"prose_history":      {"Historical prose", "Історична проза"},
	"sf_fantasy_city":    {"Urban fantasy", "Міське фентезі"},
	"city_fantasy":       {"Urban fantasy", "Міське фентезі"},
	"detective":          {"Detective", "Детектив"},
	"prose_su_classics":  {"Soviet classics", "Радянська класика"},
	"child_prose":        {"Children's prose", "Дитяча проза"},
	"dramaturgy":         {"Drama", "Драматургія"},
	"science":            {"Science", "Наука"},
	"nonf_biography":     {"Biography", "Біографії та мемуари"},
	"foreign_fantasy":    {"Foreign fantasy", "Зарубіжне фентезі"},
	"fantasy_action":     {"Action fantasy", "Бойове фентезі"},
	"nonf_criticism":     {"Criticism", "Критика"},
	"fantasy":            {"Fantasy", "Фентезі"},
	"romance_sf":         {"Romance SF", "Любовна фантастика"},
	"love_sf":            {"Romance SF", "Любовна фантастика"},
	"child_tale":         {"Fairy tales", "Казки"},
	"adv_geo":            {"Travel", "Подорожі"},
	"thriller":           {"Thriller", "Трилер"},
	"sf_realrpg":         {"RealRPG", "РеалРПГ"},
	"realrpg":            {"RealRPG", "РеалРПГ"},
	"children":           {"Children's books", "Дитячі книги"},
	"sf_technofantasy":   {"Technofantasy", "Технофентезі"},
	"child_det":          {"Children's detective", "Дитячий детектив"},
	"poetry":             {"Poetry", "Поезія"},
	"novel":              {"Novel", "Роман"},
	"det_crime":          {"Crime", "Кримінальний детектив"},
	"child_education":    {"Children's education", "Дитяча освітня література"},
	"adv_maritime":       {"Sea adventure", "Морські пригоди"},
	"other":              {"Other", "Інше"},
	"boyar_anime":        {"Boyar anime", "Бояр-аніме"},
	"det_history":        {"Historical detective", "Історичний детектив"},
	"sci_tech":           {"Technology", "Техніка"},
	"sci_politics":       {"Politics", "Політика"},
	"humor_verse":        {"Humorous verse", "Гумористичні вірші"},
	"sf_mystic":          {"Mystic", "Містика"},
	"sci_phys":           {"Physics", "Фізика"},
	"det_espionage":      {"Spy fiction", "Шпигунський детектив"},
	"adv_animal":         {"Nature and animals", "Природа і тварини"},
	"sf_postapocalyptic": {"Post-apocalyptic", "Постапокаліпсис"},
	"religion_esoterics": {"Esoterics", "Езотерика"},
	"prose_military":     {"War prose", "Воєнна проза"},
	"humor_fantasy":      {"Humorous fantasy", "Гумористичне фентезі"},
	"det_classic":        {"Classic detective", "Класичний детектив"},
	"sci_math":           {"Mathematics", "Математика"},
	"ref_ref":            {"Reference", "Довідники"},
	"ref_encyc":          {"Encyclopedias", "Енциклопедії"},
	"prose":              {"Prose", "Проза"},
	"nonfiction":         {"Nonfiction", "Нон-фікшн"},
	"historical_fantasy": {"Historical fantasy", "Історичне фентезі"},
	"fanfiction":         {"Fan fiction", "Фанфік"},
	"antique":            {"Antique literature", "Стародавня література"},
	"sci_popular":        {"Popular science", "Науково-популярне"},
	"sci_philosophy":     {"Philosophy", "Філософія"},
	"samizdat":           {"Self-published", "Самвидав"},
}

// GenreName returns the name of an FB2 genre code; anything else (a Calibre
// tag, an unknown code) is returned as it is.
func GenreName(code string, lang i18n.Lang) string {
	n, ok := genres[code]
	switch {
	case !ok:
		return code
	case lang == i18n.UK:
		return n[1]
	default:
		return n[0]
	}
}
