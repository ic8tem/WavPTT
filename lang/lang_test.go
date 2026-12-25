package lang

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// testi passati a T/tv con una variabile, che la ricerca nel codice non trova da sola
var extra = []string{
	"Chiaro", "Notte", "Nero", "Blu", "Viola", "Verde",
	"Play: ascolto sull'uscita audio predefinita, senza PTT.",
	"(concedi a WavPTT l'accesso in Impostazioni di Sistema > Privacy e sicurezza > Accessibilità)",
	"(servono una sessione X11 e nessun altro programma che li usi)",
	"(bloccati da un altro programma)",
}

// testi della guida uguali in tutte le lingue
var fixedText = map[string]bool{
	"F1...F8": true, "Ctrl+Alt+F1...F8": true, "Esc": true, "...": true, "-": true, "WAV/": true, "WavPTT.ini": true,
	"TX MIXER": true, "PTT": true, "RTS/DTR/TCI": true, "ExpertSDR (SunSDR)": true,
	"300-2700 Hz": true, "500-2400 Hz": true, "500-2100 Hz": true, "": true,
	"1.": true, "2.": true, "3.": true, "4.": true, "5.": true,
	"Mac: Core Audio. Linux: ALSA / PulseAudio / PipeWire.": true,
}

// sourceKeys: tutti i testi traducibili presenti nel codice.
func sourceKeys(t *testing.T) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if !fixedText[s] && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	lit := func(e ast.Expr) (string, bool) {
		if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.STRING {
			s, err := strconv.Unquote(b.Value)
			return s, err == nil
		}
		return "", false
	}
	var list []string
	for _, p := range []string{"../*.go", "../core/*.go", "../tci/*.go"} {
		m, _ := filepath.Glob(p)
		list = append(list, m...)
	}
	sort.Strings(list)
	for _, f := range list {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(src, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				name := ""
				switch fn := x.Fun.(type) {
				case *ast.SelectorExpr:
					if p, ok := fn.X.(*ast.Ident); ok && p.Name == "lang" {
						name = fn.Sel.Name
					}
				case *ast.Ident:
					name = fn.Name
				}
				if len(x.Args) > 0 && (name == "T" || name == "F" || name == "Errorf" || name == "tv") {
					if s, ok := lit(x.Args[0]); ok {
						add(s)
					}
				}
			case *ast.CompositeLit: // voci della guida: {'p', "termine", "testo"}
				if filepath.Base(f) == "help.go" && x.Type == nil && len(x.Elts) == 3 {
					for _, e := range x.Elts[1:] {
						if s, ok := lit(e); ok {
							add(s)
						}
					}
				}
			}
			return true
		})
	}
	for _, s := range extra {
		add(s)
	}
	return out
}

func esc(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }

// TestChiavi: chiavi.txt corrisponde ai testi del codice.
// Per riscriverlo: AGGIORNA=1 go test -run TestChiavi ./lang
func TestChiavi(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Elenco delle chiavi (testi italiani) da tradurre, una per riga. Generato da lang_test.go.\n")
	for _, k := range sourceKeys(t) {
		b.WriteString(esc(k) + "\n")
	}
	if os.Getenv("AGGIORNA") != "" {
		if err := os.WriteFile("lingue/chiavi.txt", []byte(b.String()), 0644); err != nil {
			t.Fatal(err)
		}
	}
	old, _ := os.ReadFile("lingue/chiavi.txt")
	if strings.ReplaceAll(string(old), "\r\n", "\n") != b.String() {
		t.Error("chiavi.txt non aggiornato: AGGIORNA=1 go test -run TestChiavi ./lang")
	}
	for _, s := range extra { // i testi elencati a mano devono esistere davvero nel codice
		found := false
		m, _ := filepath.Glob("../*.go")
		for _, f := range m {
			src, _ := os.ReadFile(f)
			found = found || strings.Contains(string(src), `"`+s+`"`)
		}
		if !found {
			t.Errorf("testo non più nel codice: %q", s)
		}
	}
}

var verb = regexp.MustCompile(`%[^a-zA-Z%]*[a-zA-Z%]`)

func edges(s string) string {
	return fmt.Sprint(len(s)-len(strings.TrimLeft(s, " ")), len(s)-len(strings.TrimRight(s, " ")))
}

// TestLingue controlla ogni lingua: voci mancanti, di troppo, doppie, segnaposto,
// spazi, a capo, numeri e nomi tecnici persi, scelte uguali nello stesso menu.
func TestLingue(t *testing.T) {
	keys := sourceKeys(t)
	isKey := map[string]bool{}
	for _, k := range keys {
		isKey[k] = true
	}
	tech := regexp.MustCompile(`\d+|WavPTT|\bPTT\b|\bTCI\b|TX MIXER|\bRTS\b|\bDTR\b|\bWAV\b|\bMME\b|ExpertSDR|Ctrl\+\w+|/dev/|dialout|\bdB\b|\bHz\b`)
	count := func(s string) map[string]int {
		m := map[string]int{}
		for _, x := range tech.FindAllString(s, -1) {
			m[x]++
		}
		return m
	}
	for _, l := range Languages[1:] {
		b, err := files.ReadFile("lingue/" + l.Code + ".txt")
		if err != nil {
			t.Errorf("%s: file mancante", l.Code)
			continue
		}
		dup := map[string]bool{}
		for n, line := range strings.Split(string(b), "\n") {
			if line == "" || line[0] == '#' {
				continue
			}
			k, _, ok := strings.Cut(line, "\t")
			if !ok || strings.Count(line, "\t") != 1 {
				t.Errorf("%s riga %d: tabulazione mancante o doppia", l.Code, n+1)
			}
			if dup[k] {
				t.Errorf("%s: voce doppia %q", l.Code, k)
			}
			dup[k] = true
		}
		m := Parse(string(b))
		for k := range m {
			if !isKey[k] {
				t.Errorf("%s: voce di troppo %q", l.Code, k)
			}
		}
		for _, k := range keys {
			v, ok := m[k]
			if !ok {
				t.Errorf("%s: manca %q", l.Code, k)
				continue
			}
			if a, b := strings.Join(verb.FindAllString(k, -1), ""), strings.Join(verb.FindAllString(v, -1), ""); a != b {
				t.Errorf("%s: segnaposto %s invece di %s in %q", l.Code, b, a, v)
			}
			if edges(k) != edges(v) || strings.Count(k, "\n") != strings.Count(v, "\n") {
				t.Errorf("%s: spazi o a capo diversi in %q", l.Code, v)
			}
			// i nomi tecnici e i numeri della chiave: se la voce è scalata di una riga, saltano
			cv := count(v)
			for x := range count(k) {
				if cv[x] == 0 {
					t.Errorf("%s: manca %s in %q", l.Code, x, v)
				}
			}
			if k == v {
				t.Logf("%s: uguale all'italiano: %q", l.Code, k)
			}
		}
		// la guida e i messaggi citano pulsanti e menu con lo stesso nome che hanno nella finestra
		for part, terms := range map[string][]string{
			"F%d: nessun file assegnato": {"File WAV..."},
			"Il bottone \"File WAV...":   {"File WAV..."},
			"attende il Ritardo":         {"Ritardo (ms)"},
			"Il menu Colori":             {"Colori", "Help", "Chiaro", "Notte", "Nero", "Blu", "Viola", "Verde"},
			"Il menu Lingua":             {"Lingua", "Colori"},
			"Conversione a 8000":         {"VOLUME"},
			"Play: ascolto":              {"Play"},
		} {
			for _, k := range keys {
				if strings.HasPrefix(k, part) {
					for _, x := range terms {
						if !strings.Contains(m[k], m[x]) {
							t.Errorf("%s: %q non cita %q", l.Code, m[k], m[x])
						}
					}
				}
			}
		}
		seen := map[string]string{}
		for _, k := range extra[:6] {
			if o, ok := seen[m[k]]; ok {
				t.Errorf("%s: %s e %s hanno lo stesso nome", l.Code, k, o)
			}
			seen[m[k]] = k
		}
	}
}

// TestFont: ogni segno che la libreria grafica non sa disegnare è nel carattere
// aggiuntivo, normale e grassetto (altrimenti: tools/font.py).
func TestFont(t *testing.T) {
	defer Set("it")
	names := ""
	for _, l := range Languages {
		names += l.Name
	}
	for _, l := range Languages {
		Set(l.Code)
		text := names
		for _, v := range cur.Load().m {
			text += v
		}
		for _, bold := range []bool{false, true} {
			n, data := Font(bold)
			f, err := sfnt.Parse(data)
			if err != nil {
				t.Fatalf("%s: %v", n, err)
			}
			miss := map[rune]bool{}
			for _, r := range text {
				// latino, greco, cirillico e punteggiatura: li ha Fyne
				if r < 0x0530 || r >= 0x1E00 && r < 0x2060 || r == '№' || r == '\u200c' || r == '\u200d' {
					continue
				}
				if i, err := f.GlyphIndex(nil, r); (err != nil || i == 0) && !miss[r] {
					miss[r] = true
					t.Errorf("%s: %c (%U) manca in %s", l.Code, r, r, n)
				}
			}
		}
	}
}

// TestComposizione: composte come fa la libreria grafica, le parole non hanno
// segni mancanti (la composizione può spezzare un segno in altri, come ำ in tailandese).
func TestComposizione(t *testing.T) {
	defer Set("it")
	for _, l := range Languages {
		Set(l.Code)
		words := map[string]bool{}
		for _, i := range Languages {
			words[i.Name] = true
		}
		for _, v := range cur.Load().m {
			for _, w := range strings.Fields(v) {
				words[w] = true
			}
		}
		for _, bold := range []bool{false, true} {
			n, data := Font(bold)
			face, err := font.ParseTTF(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			for w := range words {
				for _, p := range strings.FieldsFunc(w, func(r rune) bool { return r < 0x0530 || r >= 0x1E00 && r < 0x2060 }) {
					r := []rune(p)
					in := shaping.Input{Text: r, RunEnd: len(r), Direction: di.DirectionLTR, Face: face, Size: fixed.I(14), Script: language.LookupScript(r[0])}
					if isR(r[0]) {
						in.Direction = di.DirectionRTL
					}
					for _, g := range (&shaping.HarfbuzzShaper{}).Shape(in).Glyphs {
						if g.GlyphID == 0 {
							t.Errorf("%s: segno mancante componendo %q con %s", l.Code, p, n)
							break
						}
					}
				}
			}
		}
	}
}

func TestMancante(t *testing.T) {
	defer Set("it")
	Set("sl")
	if T("Testo aggiunto domani") != "Testo aggiunto domani" || F("Nuovo %d di %s", 3, "x") != "Nuovo 3 di x" {
		t.Error("un testo non tradotto deve restare in italiano")
	}
	cur.Store(&table{code: "xx", m: map[string]string{"a %d": "b %s %s"}})
	if s := F("a %d", 1); s != "a 1" {
		t.Errorf("segnaposto sbagliati: %q", s)
	}
	e := Errorf("audio vuoto")
	Set("en")
	if e.Error() == "audio vuoto" {
		t.Error("l'errore deve seguire la lingua in uso")
	}
	Set("??")
	if Code() != "it" || e.Error() != "audio vuoto" {
		t.Error("lingua sconosciuta")
	}
}

func TestFromLocale(t *testing.T) {
	for loc, want := range map[string]string{
		"it-IT-Latn": "it", "sl-SI-Latn": "sl", "pt-BR-Latn": "pt-br", "pt-PT": "pt", "zh-CN-Hans": "zh", "zh-TW-Hant": "zh-tw",
		"zh-HK": "zh-tw", "no-NO": "nb", "nn-NO": "nb", "fil-PH-Latn": "tl", "en_US.UTF-8": "en", "fi-FI": "it", "und-ZZ-Zzzz": "it", "": "it", "C.UTF-8": "it",
	} {
		if got := FromLocale(loc); got != want {
			t.Errorf("%s: %s invece di %s", loc, got, want)
		}
	}
}

func TestVis(t *testing.T) {
	defer Set("it")
	Set("he")
	for in, want := range map[string]string{
		"PTT COM1":                  "PTT COM1",
		"אבג דהו":                   "אבג דהו",
		"אבג.":                      ".|אבג",
		"אבג 300 דהו":               "דהו| |300| |אבג",
		"אבג (דה) ו":                "ו| (|דה|) |אבג",
		"אבג COM1 RTS (x) דהו.":     ".|דהו| |COM1 RTS (x)| |אבג",
		"אבג /dev/cu.*; דהו":        "דהו| ;|/dev/cu.*| |אבג",
		"אבג (RTS), דה":             "דה| ,(|RTS|) |אבג",
		"مشغّل رسائل WAV":           "WAV| |مشغّل رسائل",
		"אבג «x» (y z), דה":         "דה| ,(|y z|) «|x|» |אבג",
		"אבג PTT (x: y; /dev/a...)": "PTT (x: y; /dev/a...)| |אבג",
		"PTT (x דה)":                "(|דה| |x|) |PTT",
		"إلى Hz، الضاغط":            "الضاغط| ،|Hz| |إلى",
		"אבג 3 dB":                  "3 dB| |אבג",
		"א\nב":                      "א\nב",
	} {
		if got := strings.ReplaceAll(Vis(in), lrm, "|"); got != want {
			t.Errorf("%q: %q invece di %q", in, got, want)
		}
	}
	Set("it")
	if Vis("אבג.") != "אבג." {
		t.Error("fuori da ar/he/ur il testo non si tocca")
	}
}

func TestWrap(t *testing.T) {
	m := func(s string) float32 { return float32(len([]rune(s))) }
	if got := strings.Join(Wrap("uno due tre quattro", 8, m), "|"); got != "uno due|tre|quattro" {
		t.Error(got)
	}
	if got := strings.Join(Wrap("attende 50 ms poi", 11, m), "|"); got != "attende|50 ms poi" {
		t.Error(got)
	}
	if got := strings.Join(Wrap("一二三四、五六", 4, m), "|"); got != "一二三|四、五六" {
		t.Error(got)
	}
}
