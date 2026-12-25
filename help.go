package main

import (
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"wavptt/lang"
)

// Testo della guida, diviso in voci traducibili (chiave = testo italiano).
// Le righe vanno a capo da sole.
type helpItem struct {
	kind byte   // 'h' titolo di sezione, 'p' paragrafo, 'd' termine e spiegazione
	term string // solo per 'd'
	text string
}

var helpItems = []helpItem{
	{'p', "", "WavPTT - riproduttore di messaggi WAV con PTT su porta seriale\nper Windows, Mac e Linux"},

	{'h', "", "COME FUNZIONA"},
	{'p', "", "Quando premi una memoria (bottoni F1...F8 o tasti F1...F8), il programma:"},
	{'d', "1.", "apre la porta scelta nel menu PTT (oppure si collega alla radio tramite TCI, vedi sotto);"},
	{'d', "2.", "porta allo stato alto (attivo) la linea scelta, RTS oppure DTR; l'altra linea resta bassa;"},
	{'d', "3.", "attende il Ritardo (ms) impostato (da 0 a 300 ms);"},
	{'d', "4.", "riproduce il file WAV della memoria sulla scheda audio TX MIXER;"},
	{'d', "5.", "a fine file abbassa la linea e chiude la porta."},

	{'h', "", "TASTI"},
	{'d', "F1...F8", "memoria, con la finestra di WavPTT attiva"},
	{'d', "Ctrl+Alt+F1...F8", "memoria, anche quando lavori in altri programmi (su Mac: Ctrl+Option+F1...F8)"},
	{'d', "Esc", "interrompe la trasmissione e rilascia il PTT (con la finestra di WavPTT attiva)"},
	{'p', "", "Se all'avvio anche una sola combinazione Ctrl+Alt+F1...F8 e' gia' usata da un altro programma, compare un avviso rosso lampeggiante e tutti i comandi Ctrl+Alt restano disattivati fino alla chiusura."},
	{'p', "", "Mac: i tasti globali richiedono il permesso in Impostazioni di Sistema > Privacy e sicurezza > Accessibilita'. Se i tasti F1...F8 comandano luminosita' e volume, premili insieme al tasto fn."},
	{'p', "", "Linux: i tasti globali funzionano nelle sessioni X11 (non Wayland)."},

	{'h', "", "PIU' MEMORIE IN FILA"},
	{'p', "", "Se premi altre memorie mentre una sta suonando, vengono messe in coda nell'ordine in cui le premi. Finita una, il programma attende 50 ms e fa partire la successiva, senza rilasciare il PTT. Il PTT si rilascia solo alla fine dell'ultima memoria in coda."},

	{'h', "", "ASSEGNARE I FILE WAV"},
	{'p', "", "Il bottone \"File WAV...\" apre la finestra delle memorie:"},
	{'d', "...", "sceglie il file WAV per quella memoria"},
	{'d', "Play", "ascolto di prova sull'uscita audio predefinita del computer, senza attivare il PTT (con filtro, compressore e volume)"},
	{'d', "Stop", "ferma l'ascolto di prova"},
	{'d', "Salva", "copia i file scelti nella sottocartella WAV, accanto al programma, e salva le memorie"},
	{'d', "Annulla", "chiude senza salvare"},

	{'h', "", "AUDIO"},
	{'p', "", "Windows: la scheda audio viene usata tramite il driver MME."},
	{'p', "", "Mac: Core Audio. Linux: ALSA / PulseAudio / PipeWire."},
	{'p', "", "La scheda viene impegnata sempre a 8000 campioni al secondo (16 bit). I file WAV con frequenza diversa vengono convertiti a 8000 Hz prima di partire; la conversione taglia le frequenze sopra circa 3,8 kHz."},

	{'h', "", "FILTRO (menu a tendina accanto al cursore del volume)"},
	{'d', "Nessun filtro", "audio senza filtro passa banda"},
	{'d', "300-2700 Hz", "passa banda per la SSB \"normale\""},
	{'d', "500-2400 Hz", "passa banda piu' stretto, voce piu' penetrante"},
	{'d', "500-2100 Hz", "passa banda ancora piu' stretto, per segnali deboli"},
	{'p', "", "I filtri sono Butterworth del 4 ordine su entrambi i lati."},

	{'h', "", "COMPRESSORE (menu a tendina: off oppure da 3 a 13 dB, a scatti di 1 dB)"},
	{'p', "", "Con N dB scelti, i picchi piu' forti del messaggio vengono ridotti di N dB (rapporto 2:1, soglia 2N dB sotto il picco, attacco 5 ms, rilascio 150 ms) e poi si recuperano N dB: i picchi restano allo stesso livello, le parti deboli salgono fino a N dB."},

	{'h', "", "SCHEMA DI LAVORAZIONE"},
	{'p', "", "Conversione a 8000 Hz, compressore, filtro, amplificazione (VOLUME), limitazione dei picchi."},

	{'h', "", "IMPOSTAZIONI"},
	{'d', "TX MIXER", "scheda audio di uscita verso il trasmettitore"},
	{'d', "VOLUME", "livello del file WAV verso la scheda audio. Il cursore ha andamento logaritmico e a ogni avvio parte dal massimo: a sinistra (0) silenzio, poco dopo il livello originale, a destra il massimo (circa 1000 volte). Vale anche per il Play di prova. Il nuovo livello si applica dalla memoria successiva; se il segnale distorce (suono \"rotto\"), abbassalo."},
	{'d', "Filtro", "passa banda sull'audio emesso"},
	{'d', "Compressore", "compressione sull'audio emesso: off oppure 3...13 dB"},
	{'d', "PTT", "porta seriale che comanda il PTT (Windows: COM1...; Mac: /dev/cu.*; Linux: /dev/ttyUSB0...)"},
	{'d', "RTS/DTR/TCI", "linea della porta usata per il PTT, oppure TCI"},
	{'d', "Ritardo (ms)", "attesa tra PTT attivo e inizio dell'audio (0-300)"},
	{'p', "", "I menu TX MIXER e PTT si aggiornano ogni volta che li apri, quindi un'interfaccia USB collegata dopo l'avvio compare nell'elenco."},
	{'p', "", "Linux: per usare la porta seriale l'utente deve far parte del gruppo \"dialout\" (sudo usermod -aG dialout $USER, poi rientrare)."},

	{'h', "", "PTT E AUDIO TRAMITE TCI (SunSDR / ExpertSDR e programmi compatibili)"},
	{'p', "", "Scegli TCI accanto a RTS e DTR: al posto della porta seriale compare l'indirizzo del server TCI, nella forma host:porta."},
	{'d', "ExpertSDR (SunSDR)", "127.0.0.1:40001  (valore iniziale)"},
	{'d', "AetherSDR, Thetis e altri", "di solito porta 50001"},
	{'p', "", "Se la radio e' su un altro computer, scrivi il suo indirizzo di rete (per esempio 192.168.1.20:40001)."},
	{'p', "", "Con TCI il programma:"},
	{'d', "1.", "si collega alla radio e attiva la trasmissione con \"trx\" e sorgente audio TCI;"},
	{'d', "2.", "attende il Ritardo (ms) mandando silenzio;"},
	{'d', "3.", "manda il file WAV alla radio attraverso il TCI, lavorato come sempre (8000 Hz, compressore, filtro, volume);"},
	{'d', "4.", "a fine audio rilascia la trasmissione e chiude il collegamento."},
	{'p', "", "Con TCI la scheda audio TX MIXER non serve e resta disattivata. In ExpertSDR il TCI deve essere abilitato (Opzioni > TCI) e deve poter comandare la trasmissione. Se la radio non risponde, il motivo compare nella riga di stato e la trasmissione non parte."},

	{'h', "", "COLORI"},
	{'p', "", "Il menu Colori, accanto al bottone Help, sceglie lo schema: Chiaro, Notte, Nero, Blu, Viola, Verde. La scelta si applica subito ed e' salvata in WavPTT.ini."},

	{'h', "", "LINGUA"},
	{'p', "", "Il menu Lingua, accanto al menu Colori, sceglie la lingua del programma e di questa guida. La scelta si applica subito ed e' salvata in WavPTT.ini."},

	{'h', "", "DOVE SONO I DATI"},
	{'p', "", "Tutto resta nella cartella del programma (su Mac: nella cartella che contiene WavPTT.app):"},
	{'d', "WavPTT.ini", "impostazioni e memorie"},
	{'d', "WAV/", "copie dei file WAV assegnati"},
	{'p', "", "Il programma non scrive nulla in AppData o nelle cartelle di sistema. La cartella deve essere scrivibile: su Mac conviene tenere WavPTT.app in una cartella propria (per esempio Documenti/WavPTT), non in Applicazioni."},

	{'h', "", "NOTE"},
	{'d', "-", "Formati accettati: WAV PCM (8/16/24/32 bit) e float, mono o stereo."},
	{'d', "-", "Se la porta e' occupata da un altro programma, il PTT non si attiva e l'audio non parte: lo vedi scritto nella riga di stato."},
}

const helpWidth = 664 // larghezza del testo della guida (px)

// helpView disegna la guida nella lingua in uso, da destra a sinistra per
// arabo, ebraico e urdu.
type helpView struct{ widget.BaseWidget }

func newHelpView() *helpView {
	v := &helpView{}
	v.ExtendBaseWidget(v)
	return v
}

func (v *helpView) CreateRenderer() fyne.WidgetRenderer {
	r := &helpRenderer{}
	r.Refresh()
	return r
}

type helpRenderer struct {
	objs []fyne.CanvasObject
	size fyne.Size
}

func (r *helpRenderer) Layout(fyne.Size)             {}
func (r *helpRenderer) MinSize() fyne.Size           { return r.size }
func (r *helpRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *helpRenderer) Destroy()                     {}

func (r *helpRenderer) Refresh() {
	// a spaziatura fissa come sempre; le altre scritture usano il carattere aggiuntivo
	mono := true
	switch lang.Code() {
	case "ar", "he", "ur", "hi", "bn", "th", "zh", "zh-tw", "ja", "ko":
		mono = false
	}
	size, col := theme.TextSize(), curPal().tx
	style := fyne.TextStyle{Monospace: mono}
	bold := fyne.TextStyle{Monospace: mono, Bold: !mono}
	width := func(st fyne.TextStyle) func(string) float32 {
		return func(s string) float32 { return fyne.MeasureText(lang.Vis(s), size, st).Width }
	}
	// posizioni intere: a metà di un pixel il testo viene sfocato
	lineH := float32(math.Ceil(float64(fyne.MeasureText("Mg", size, style).Height)))
	rtl := lang.RTL()
	r.objs = nil
	y := float32(0)
	put := func(s string, x, y float32, st fyne.TextStyle) {
		s = lang.Vis(s)
		t := canvas.NewText(s, col)
		t.TextSize, t.TextStyle = size, st
		if rtl {
			x = helpWidth - x - t.MinSize().Width
		}
		t.Move(fyne.NewPos(float32(math.Round(float64(x))), y))
		t.Resize(t.MinSize())
		r.objs = append(r.objs, t)
	}
	para := func(s string, x float32, st fyne.TextStyle) {
		for _, p := range strings.Split(lang.T(s), "\n") {
			for _, l := range lang.Wrap(p, helpWidth-x, width(st)) {
				put(l, x, y, st)
				y += lineH
			}
		}
	}
	const indent = 17
	for i := 0; i < len(helpItems); i++ {
		switch it := helpItems[i]; it.kind {
		case 'h':
			y += lineH
			para(it.text, 0, bold)
		case 'p':
			para(it.text, 0, style)
		case 'd':
			// colonna dei termini larga quanto il più lungo del gruppo
			j, tw := i, float32(0)
			for ; j < len(helpItems) && helpItems[j].kind == 'd'; j++ {
				tw = fyne.Max(tw, width(style)(lang.T(helpItems[j].term)))
			}
			for ; i < j; i++ {
				put(lang.T(helpItems[i].term), indent, y, style)
				para(helpItems[i].text, indent+tw+indent, style)
			}
			i--
		}
	}
	r.size = fyne.NewSize(helpWidth, y)
}
