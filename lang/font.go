package lang

import "embed"

// I caratteri della libreria grafica coprono latino, greco e cirillico. Per le altre
// scritture qui ci sono sottoinsiemi di Noto Sans (licenza OFL, font/OFL.txt) con i
// soli segni usati nelle traduzioni e nel menu Lingua. Si rigenerano con tools/font.py.
//
//go:embed font/*.ttf
var fontFS embed.FS

// Font: nome e contenuto del carattere aggiuntivo per la lingua in uso. Cinese,
// giapponese e coreano ne hanno uno ciascuno: gli stessi segni si disegnano in modo diverso.
func Font(bold bool) (string, []byte) {
	n := "base"
	switch c := Code(); c {
	case "ja", "ko", "zh", "zh-tw":
		n = c
	}
	if bold {
		n += "-b"
	}
	b, _ := fontFS.ReadFile("font/" + n + ".ttf")
	return "lingue-" + n + ".ttf", b
}
