package lang

import (
	"strings"
	"unicode"
)

// RTL: la lingua in uso si scrive da destra a sinistra.
func RTL() bool {
	switch Code() {
	case "ar", "he", "ur":
		return true
	}
	return false
}

// I segni che si appoggiano a una lettera (vocali, shadda) valgono come arabi o
// ebraici se sono in quei blocchi: per Unicode la loro scrittura è "ereditata".
func isR(r rune) bool {
	return unicode.In(r, unicode.Arabic, unicode.Hebrew) || r == 'ـ' || r == '؛' || r == '؟' ||
		unicode.IsMark(r) && r >= 0x0590 && r <= 0x06FF
}
func isL(r rune) bool {
	return !isR(r) && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r))
}

var mirror = map[rune]rune{'(': ')', ')': '(', '[': ']', ']': '[', '<': '>', '>': '<', '«': '»', '»': '«'}

const lrm = "\u200e"

// Vis prepara un testo arabo, ebraico o urdu per Fyne. Fyne compone bene ogni
// tratto, ma mette i tratti uno dopo l'altro da sinistra a destra anche nelle
// frasi che vanno da destra a sinistra: qui i tratti vengono messi già
// nell'ordine in cui si vedono, separati da un segno invisibile (LRM).
// Da usare solo per i testi disegnati da Fyne, non per i titoli delle finestre.
func Vis(s string) string {
	if !RTL() || strings.IndexFunc(s, isR) < 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = visLine([]rune(l))
	}
	return strings.Join(lines, "\n")
}

// pairs: per ogni parentesi o virgoletta la posizione della compagna, -1 se manca.
func pairs(t []rune) []int {
	p := make([]int, len(t))
	var stack []int
	for i, r := range t {
		p[i] = -1
		switch r {
		case '(', '[', '«':
			stack = append(stack, i)
		case ')', ']', '»', '"':
			for k := len(stack) - 1; k >= 0; k-- {
				if o := t[stack[k]]; o == mirror[r] || r == '"' && o == '"' {
					p[i], p[stack[k]] = stack[k], i
					stack = stack[:k]
					break
				}
			}
			if r == '"' && p[i] < 0 {
				stack = append(stack, i)
			}
		}
	}
	return p
}

// visLine segue le regole di Unicode (UAX 9) semplificate; i numeri valgono come
// testo latino, così "3 dB" e "300-2700 Hz" restano interi.
func visLine(t []rune) string {
	n := len(t)
	const L, R, side = 1, 2, 3 // tratto latino, lettera araba o ebraica, segno nel verso della frase
	cl := make([]int, n)
	for i, r := range t {
		switch {
		case isR(r):
			cl[i] = R
		case isL(r):
			cl[i] = L
		}
	}
	// parentesi e virgolette: le due compagne vanno sempre dalla stessa parte
	for i, c := range pairs(t) {
		if c <= i {
			continue
		}
		v := side
		for k := i - 1; k >= 0; k-- {
			if cl[k] != 0 {
				if cl[k] == L {
					v = L
				}
				break
			}
		}
		latin := false
		for k := i + 1; k < c; k++ {
			latin = latin || cl[k] == L
			if cl[k] == R {
				v = side
			}
		}
		if !latin {
			v = side
		}
		cl[i], cl[c] = v, v
	}
	for i := 0; i < n; {
		if cl[i] != 0 {
			i++
			continue
		}
		j := i
		for j < n && cl[j] == 0 {
			j++
		}
		left, right := i > 0 && cl[i-1] == L, j < n && cl[j] == L
		a, b := i, j
		switch {
		case left && right:
			a = j
		case left: // segni attaccati alla fine (/dev/cu.*)
			for k := i; k < j && t[k] != ' '; k++ {
				if strings.ContainsRune("/*+%", t[k]) {
					a = k + 1
				}
			}
		case right: // e all'inizio (/dev, $USER)
			for b > i && strings.ContainsRune("/*+-.$", t[b-1]) {
				b--
			}
			if b > 0 && cl[b-1] == R {
				b = j
			}
		}
		for k := i; k < j; k++ {
			if k < a || k >= b {
				cl[k] = L
			} else {
				cl[k] = side
			}
		}
		i = j
	}
	var parts []string
	for i := 0; i < n; {
		j := i
		switch {
		case cl[i] == L:
			for j < n && cl[j] == L {
				j++
			}
			parts = append(parts, string(t[i:j]))
		case isR(t[i]):
			for j < n {
				if isR(t[j]) {
					j++
					continue
				}
				k := j
				for k < n && t[k] == ' ' && cl[k] == side {
					k++
				}
				if k == j || k == n || !isR(t[k]) {
					break
				}
				j = k
			}
			parts = append(parts, string(t[i:j]))
		default:
			var b []rune
			for j < n && cl[j] == side {
				r := t[j]
				if m, ok := mirror[r]; ok {
					r = m
				}
				b = append([]rune{r}, b...)
				j++
			}
			parts = append(parts, string(b))
		}
		i = j
	}
	for a, b := 0, len(parts)-1; a < b; a, b = a+1, b-1 {
		parts[a], parts[b] = parts[b], parts[a]
	}
	return strings.Join(parts, lrm)
}

// Fit accorcia dalla fine un testo da destra a sinistra (Fyne taglierebbe
// l'inizio della frase). Il risultato è già pronto per Fyne.
func Fit(s string, width float32, measure func(string) float32) string {
	v := Vis(s)
	if v == s || width <= 0 || measure(v) <= width {
		return v
	}
	for r := []rune(s); len(r) > 1; {
		r = r[:len(r)-1]
		if v = Vis(strings.TrimRight(string(r), " ") + "…"); measure(v) <= width {
			break
		}
	}
	return v
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r >= 0x3000 && r <= 0x303F || r == 'ー' || r >= 0xFF00 && r <= 0xFFEF
}

const (
	noStart = "、。，．）」』】》！？：；ー々％ぁぃぅぇぉっゃゅょァィゥェォッャュョ,.;:!?)]"
	noEnd   = "（「『【《(["
)

func canBreak(a, b rune) bool {
	return (isCJK(a) || isCJK(b)) && !strings.ContainsRune(noStart, b) && !strings.ContainsRune(noEnd, a) && b != ' '
}

// beforeUnit: lo spazio in posizione i sta tra un numero e la sua unità (50 ms).
func beforeUnit(r []rune, i int) bool {
	if !unicode.IsDigit(r[i-1]) && r[i-1] != 'N' {
		return false
	}
	rest := string(r[i+1:])
	for _, u := range []string{"ms", "мс", "dB", "Hz", "kHz"} {
		if strings.HasPrefix(rest, u) {
			return true
		}
	}
	return false
}

// Wrap divide un testo in righe larghe al massimo width: agli spazi e, in cinese
// e giapponese, tra un carattere e l'altro.
func Wrap(s string, width float32, measure func(string) float32) []string {
	var lines []string
	line := ""
	add := func(w string) {
		if line != "" && measure(strings.TrimRight(line+w, " ")) > width {
			lines = append(lines, strings.TrimRight(line, " "))
			line = ""
			w = strings.TrimLeft(w, " ")
		}
		line += w
		// parola più larga della riga (tailandese senza spazi): si divide dove capita,
		// senza staccare vocali e segni
		for measure(strings.TrimRight(line, " ")) > width {
			r := []rune(line)
			k := len(r) - 1
			for k > 1 && (measure(string(r[:k])) > width || unicode.IsMark(r[k]) || strings.ContainsRune("ะาำๆฯๅ", r[k]) || strings.ContainsRune("เแโใไ", r[k-1])) {
				k--
			}
			if k < 1 {
				break
			}
			lines = append(lines, string(r[:k]))
			line = string(r[k:])
		}
	}
	r := []rune(s)
	start := 0
	for i := 1; i <= len(r); i++ {
		if i == len(r) || r[i] == ' ' && r[i-1] != ' ' && !beforeUnit(r, i) || canBreak(r[i-1], r[i]) {
			add(string(r[start:i]))
			start = i
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
