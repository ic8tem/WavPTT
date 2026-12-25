// Package lang: traduzione dell'interfaccia. L'italiano è la lingua di partenza:
// le chiavi sono i testi italiani. File: lingue/<codice>.txt (UTF-8), una voce per
// riga <chiave italiana><TAB><traduzione>; # = commento; \n = a capo.
// Voce o file mancante: si mostra il testo italiano.
package lang

import (
	"embed"
	"fmt"
	"strings"
	"sync/atomic"
)

//go:embed lingue/*.txt
var files embed.FS

// Info: codice e nome della lingua, scritto nella lingua stessa.
type Info struct{ Code, Name string }

// Languages: le voci del menu Lingua (stesso elenco e ordine di YA-PING).
var Languages = []Info{
	{"it", "Italiano"},
	{"en", "English"},
	{"de", "Deutsch"},
	{"fr", "Français"},
	{"es", "Español"},
	{"pt", "Português (Portugal)"},
	{"pt-br", "Português (Brasil)"},
	{"nl", "Nederlands"},
	{"sv", "Svenska"},
	{"nb", "Norsk (bokmål)"},
	{"da", "Dansk"},
	{"is", "Íslenska"},
	{"et", "Eesti"},
	{"lv", "Latviešu"},
	{"lt", "Lietuvių"},
	{"pl", "Polski"},
	{"cs", "Čeština"},
	{"hu", "Magyar"},
	{"ro", "Română"},
	{"el", "Ελληνικά"},
	{"ru", "Русский"},
	{"uk", "Українська"},
	{"tr", "Türkçe"},
	{"af", "Afrikaans"},
	{"ar", "العربية"},
	{"he", "עברית"},
	{"ur", "اردو"},
	{"hi", "हिन्दी"},
	{"bn", "বাংলা"},
	{"th", "ไทย"},
	{"id", "Bahasa Indonesia"},
	{"tl", "Tagalog"},
	{"zh", "中文 (简体)"},
	{"zh-tw", "中文 (繁體)"},
	{"ja", "日本語"},
	{"ko", "한국어"},
	{"sk", "Slovenčina"},
	{"sl", "Slovenščina"},
}

type table struct {
	code string
	m    map[string]string
}

var cur atomic.Pointer[table] // sostituita per intero: lettura sicura da ogni goroutine

func init() { cur.Store(&table{code: "it"}) }

// Index: posizione di un codice in Languages, -1 se non previsto.
func Index(code string) int {
	for i, l := range Languages {
		if strings.EqualFold(l.Code, strings.TrimSpace(code)) {
			return i
		}
	}
	return -1
}

// Code: lingua in uso.
func Code() string { return cur.Load().code }

// Set sceglie la lingua (codice sconosciuto: italiano).
func Set(code string) {
	t := &table{code: "it"}
	if i := Index(code); i > 0 {
		t.code = Languages[i].Code
		if b, err := files.ReadFile("lingue/" + t.code + ".txt"); err == nil {
			t.m = Parse(string(b))
		}
	}
	cur.Store(t)
}

// Parse legge un file di lingua.
func Parse(s string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimPrefix(s, "\ufeff"), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if l == "" || l[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(l, "\t")
		if !ok || k == "" || strings.TrimSpace(v) == "" {
			continue
		}
		m[strings.ReplaceAll(k, `\n`, "\n")] = strings.ReplaceAll(v, `\n`, "\n")
	}
	return m
}

// T: testo tradotto, o l'italiano se manca la traduzione.
func T(it string) string {
	if t, ok := cur.Load().m[it]; ok {
		return t
	}
	return it
}

// F: come T, con i segnaposto di fmt (%s, %d, %v).
func F(it string, args ...any) string {
	if t := T(it); t != it {
		if s := fmt.Sprintf(t, args...); !strings.Contains(s, "%!") {
			return s
		}
	}
	return fmt.Sprintf(it, args...)
}

// Err: errore il cui testo segue la lingua in uso quando viene mostrato.
type Err struct {
	key  string
	args []any
}

func (e *Err) Error() string { return F(e.key, e.args...) }

// Errorf crea un errore traducibile.
func Errorf(it string, args ...any) error { return &Err{it, args} }

// FromLocale: lingua del menu per una lingua di sistema (es. "sl-SI", "zh-TW-Hant");
// italiano se non è prevista.
func FromLocale(loc string) string {
	p := strings.FieldsFunc(strings.ToLower(loc), func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == '@' })
	if len(p) == 0 {
		return "it"
	}
	has := func(s ...string) bool {
		for _, x := range p[1:] {
			for _, y := range s {
				if x == y {
					return true
				}
			}
		}
		return false
	}
	c := p[0]
	switch c {
	case "no", "nn":
		c = "nb"
	case "fil":
		c = "tl"
	case "iw":
		c = "he"
	case "in":
		c = "id"
	case "pt":
		if has("br") {
			c = "pt-br"
		}
	case "zh":
		if has("tw", "hk", "mo", "hant") {
			c = "zh-tw"
		}
	}
	if i := Index(c); i >= 0 {
		return Languages[i].Code
	}
	return "it"
}
