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

func isR(r rune) bool {
	return unicode.In(r, unicode.Arabic, unicode.Hebrew) || r == '،' || r == '؛' || r == '؟'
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

func visLine(t []rune) string {
	n := len(t)
	ltr := make([]bool, n) // caratteri che fanno parte di un tratto da sinistra a destra
	for i, r := range t {
		ltr[i] = isL(r)
	}
	for i := 0; i < n; {
		if ltr[i] || isR(t[i]) {
			i++
			continue
		}
		j := i
		for j < n && !ltr[j] && !isR(t[j]) {
			j++
		}
		left, right := i > 0 && ltr[i-1], j < n && ltr[j]
		if left && right {
			for k := i; k < j; k++ {
				ltr[k] = true
			}
			i = j
			continue
		}
		a, b := i, j
		if left {
			// parentesi aperta dentro il tratto latino, e segni attaccati (/dev/cu.*)
			open := 0
			for k := i - 1; k >= 0 && ltr[k]; k-- {
				switch t[k] {
				case '(', '[':
					open++
				case ')', ']':
					open--
				}
			}
			end := a
			for k := a; k < j && t[k] != ' '; k++ {
				if (t[k] == ')' || t[k] == ']') && open > 0 {
					open--
					end = k + 1
				} else if strings.ContainsRune("/*+%", t[k]) {
					end = k + 1
				}
			}
			for ; a < end; a++ {
				ltr[a] = true
			}
		}
		if right {
			for b > a && strings.ContainsRune("/*+-.$", t[b-1]) {
				b--
			}
			if b < j && (b == 0 || !isR(t[b-1])) {
				for k := b; k < j; k++ {
					ltr[k] = true
				}
			}
		}
		i = j
	}
	var parts []string
	for i := 0; i < n; {
		j := i
		switch {
		case ltr[i]:
			for j < n && ltr[j] {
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
				for k < n && t[k] == ' ' && !ltr[k] {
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
			for j < n && !ltr[j] && !isR(t[j]) {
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
		if i == len(r) || r[i] == ' ' && r[i-1] != ' ' || canBreak(r[i-1], r[i]) {
			add(string(r[start:i]))
			start = i
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
