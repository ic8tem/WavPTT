// WavPTT - riproduttore di messaggi WAV con PTT su porta seriale (RTS o DTR).
// Windows, Mac e Linux.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	fynelang "fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ncruces/zenity"

	"wavptt/core"
	"wavptt/lang"
)

const appName = "WavPTT v12"

func appTitle() string { return appName + " - " + lang.T("messaggi WAV con PTT") }

//go:embed Icon.png
var iconPNG []byte

var (
	fyApp   fyne.App
	mainWin fyne.Window
	memWin  fyne.Window
	helpWin fyne.Window

	store core.Store
	cfgMu sync.Mutex
	cfg   core.Config

	hwb *hw
	eng *core.Engine

	memBtns  [8]*rbtn
	tciEd    *widget.Entry
	selTheme *widget.Select
	selLang  *widget.Select
	selMixer *widget.Select
	selCom   *widget.Select
	radio    *widget.RadioGroup
	delayEd  *delayEntry
	slider   *widget.Slider
	selFilt  *widget.Select
	selComp  *widget.Select
	statusLb *widget.Label
	warnLb   *widget.Label

	fireMu   sync.Mutex
	lastFire [8]time.Time

	releaseHotkeys = func() {}
	previewGen     atomic.Int64
)

func snapshot() core.Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg
}

func update(f func(c *core.Config)) {
	cfgMu.Lock()
	f(&cfg)
	c := cfg
	cfgMu.Unlock()
	if err := store.Save(c); err != nil {
		setStatus(core.StatusError, lang.F("Impossibile salvare WavPTT.ini nella cartella del programma: %v", err))
	}
}

// ---------------------------------------------------------------- stato

var (
	statusMu   sync.Mutex
	statusKind int
	statusText func() string // ultimo messaggio, da riscrivere se cambia la lingua
)

func setStatus(kind int, msg string) { setStatusF(kind, func() string { return msg }) }

func setStatusF(kind int, text func() string) {
	if statusLb == nil {
		return
	}
	statusMu.Lock()
	defer statusMu.Unlock()
	statusKind, statusText = kind, text
	switch kind {
	case core.StatusTX:
		statusLb.Importance = widget.DangerImportance
	case core.StatusError:
		statusLb.Importance = widget.WarningImportance
	default:
		statusLb.Importance = widget.MediumImportance
	}
	setFit(statusLb, text())
	statusLb.Refresh()
}

// setFit scrive un testo in un'etichetta che lo accorcia se non ci sta.
func setFit(l *widget.Label, s string) {
	l.SetText(lang.Fit(s, l.Size().Width-2*theme.InnerPadding(), func(t string) float32 {
		return fyne.MeasureText(t, theme.TextSize(), l.TextStyle).Width
	}))
}

func setPlaying(idx int) {
	for i, b := range memBtns {
		b.SetTX(i == idx)
	}
}

// fire: memoria richiesta da bottone, tasto o tasto globale. Se la stessa
// memoria arriva due volte entro 200 ms (tasto locale + globale) conta una volta.
func fire(i int) {
	fireMu.Lock()
	if time.Since(lastFire[i]) < 200*time.Millisecond {
		fireMu.Unlock()
		return
	}
	lastFire[i] = time.Now()
	fireMu.Unlock()
	eng.Enqueue(i)
}

func handleKey(k *fyne.KeyEvent) bool {
	switch k.Name {
	case fyne.KeyF1, fyne.KeyF2, fyne.KeyF3, fyne.KeyF4, fyne.KeyF5, fyne.KeyF6, fyne.KeyF7, fyne.KeyF8:
		fire(int(k.Name[1] - '1'))
		return true
	case fyne.KeyEscape:
		eng.Stop()
		return true
	}
	return false
}

func unfocus() {
	if mainWin != nil {
		mainWin.Canvas().Unfocus()
	}
}

// ---------------------------------------------------------------- campo ritardo

// delayEntry: accetta solo cifre (0..300) e lascia passare F1..F8 ed Esc.
type delayEntry struct{ widget.Entry }

func newDelayEntry() *delayEntry {
	e := &delayEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *delayEntry) TypedRune(r rune) {
	if r >= '0' && r <= '9' {
		e.Entry.TypedRune(r)
	}
}

func (e *delayEntry) KeyDown(k *fyne.KeyEvent) {
	if handleKey(k) {
		return
	}
	e.Entry.KeyDown(k)
}

func (e *delayEntry) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyF1, fyne.KeyF2, fyne.KeyF3, fyne.KeyF4, fyne.KeyF5, fyne.KeyF6, fyne.KeyF7, fyne.KeyF8, fyne.KeyEscape:
		return // già gestiti in KeyDown
	case fyne.KeyReturn, fyne.KeyEnter:
		unfocus()
		return
	}
	e.Entry.TypedKey(k)
}

func (e *delayEntry) FocusLost() {
	e.Entry.FocusLost()
	commitDelay()
}

func commitDelay() {
	v, err := strconv.Atoi(strings.TrimSpace(delayEd.Text))
	if err != nil {
		v = 0
	}
	v = core.ClampDelay(v)
	if delayEd.Text != strconv.Itoa(v) {
		delayEd.SetText(strconv.Itoa(v))
	}
	update(func(c *core.Config) { c.DelayMs = v })
}

// ---------------------------------------------------------------- elenchi

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// refreshLists aggiorna gli elenchi di schede audio e porte (chiamata all'avvio
// e ogni 3 secondi, così un'interfaccia USB collegata dopo compare da sola).
func refreshLists() {
	c := snapshot()
	if devs := hwb.DeviceNames(); !sameList(devs, selMixer.Options) {
		selMixer.Options = devs
		selMixer.Refresh()
	}
	if ports := comPorts(); !sameList(ports, selCom.Options) {
		selCom.Options = ports
		selCom.Refresh()
	}
	showChoice(selMixer, c.TxMixer)
	showChoice(selCom, c.Port)
}

// showChoice mostra la scelta salvata; se il dispositivo non è collegato la
// scelta resta valida e viene ritrovata quando ricompare.
func showChoice(s *widget.Select, saved string) {
	if saved == "" {
		if ph := tv("(scegli)"); s.PlaceHolder != ph {
			s.PlaceHolder = ph
			s.Refresh()
		}
		return
	}
	for _, o := range s.Options {
		if o == saved {
			if s.Selected != saved {
				s.SetSelected(saved)
			}
			return
		}
	}
	if s.Selected != "" {
		s.ClearSelected()
	}
	ph := lang.Vis(lang.F("%s (non presente)", saved))
	if s.PlaceHolder != ph {
		s.PlaceHolder = ph
		s.Refresh()
	}
}

// ---------------------------------------------------------------- finestra principale

// tv: testo tradotto, pronto per essere disegnato da Fyne.
func tv(it string) string { return lang.Vis(lang.T(it)) }

// atLeast: larghezza e altezza fisse, ma più larghe se il testo tradotto non ci sta.
type atLeast struct {
	w, h float32
	text func() float32 // larghezza necessaria al testo più lungo (nil: quella minima dell'oggetto)
}

func (a atLeast) MinSize(o []fyne.CanvasObject) fyne.Size {
	w := a.w
	if a.text != nil {
		w = fyne.Max(w, a.text())
	} else {
		w = fyne.Max(w, o[0].MinSize().Width)
	}
	return fyne.NewSize(w, a.h)
}

func (a atLeast) Layout(o []fyne.CanvasObject, s fyne.Size) {
	for _, c := range o {
		c.Resize(s)
		c.Move(fyne.NewPos(0, 0))
	}
}

func fixed(w, h float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(atLeast{w: w, h: h, text: func() float32 { return 0 }}, o)
}

// fixedBtn e fixedSel: pulsante e menu che si allargano se la voce più lunga non ci sta.
func fixedBtn(w, h float32, b *rbtn) fyne.CanvasObject {
	return container.New(atLeast{w: w, h: h}, b)
}

func fixedSel(w, h float32, s *widget.Select) fyne.CanvasObject {
	return container.New(atLeast{w: w, h: h, text: func() float32 {
		m := float32(0)
		for _, o := range s.Options {
			m = fyne.Max(m, fyne.MeasureText(o, theme.TextSize(), fyne.TextStyle{}).Width)
		}
		return m + theme.IconInlineSize() + 4*theme.InnerPadding()
	}}, s)
}

// filterOptions, compOptions, themeOptions: voci dei menu nella lingua in uso;
// la scelta si riconosce dalla posizione, non dal testo.
func filterOptions() []string {
	out := append([]string(nil), core.FilterNames...)
	out[0] = tv("Nessun filtro")
	return out
}

func compOptions() []string {
	out := []string{tv("Compressore off")}
	for db := 3; db <= 13; db++ {
		out = append(out, lang.Vis(lang.F("Compressore %d dB", db)))
	}
	return out
}

func themeOptions() []string {
	out := make([]string, len(ThemeNames))
	for i, n := range ThemeNames {
		out[i] = tv(n)
	}
	return out
}

func langOptions() []string {
	out := make([]string, len(lang.Languages))
	for i, l := range lang.Languages {
		out[i] = l.Name
	}
	return out
}

// systemLang: lingua del sistema operativo, italiano se non è tra quelle previste.
func systemLang() string {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		// su Linux senza una lingua impostata Fyne risponderebbe inglese
		v := ""
		for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
			if v = os.Getenv(k); v != "" {
				break
			}
		}
		if v == "" || v == "C" || v == "POSIX" || strings.HasPrefix(v, "C.") {
			return "it"
		}
	}
	return lang.FromLocale(string(fynelang.SystemLocale()))
}

// retexts: funzioni che riscrivono i testi di ogni finestra aperta.
var mainRetext, memRetext, helpRetext func()

// applyLang cambia la lingua a programma aperto.
func applyLang(code string) {
	lang.Set(code)
	applyTheme(themeName(snapshot().Theme)) // il carattere dipende dalla lingua
	for _, f := range []func(){mainRetext, memRetext, helpRetext} {
		if f != nil {
			f()
		}
	}
}

func buildMain() fyne.CanvasObject {
	c := snapshot()

	grid := container.NewGridWithColumns(8)
	for i := 0; i < 8; i++ {
		i := i
		memBtns[i] = newRBtn(fmt.Sprintf("F%d", i+1), func() { fire(i) })
		grid.Add(memBtns[i])
	}
	fileBtn := newRBtn(tv("File WAV..."), openMemWin)
	row1 := container.NewBorder(nil, nil, nil, fixedBtn(146, 42, fileBtn), grid)

	selMixer = widget.NewSelect(nil, func(s string) {
		if s != "" && s != snapshot().TxMixer {
			update(func(c *core.Config) { c.TxMixer = s })
		}
		unfocus()
	})
	selMixer.PlaceHolder = tv("(scegli)")
	selCom = widget.NewSelect(nil, func(s string) {
		if s != "" && s != snapshot().Port {
			update(func(c *core.Config) { c.Port = s })
		}
		unfocus()
	})
	selCom.PlaceHolder = tv("(scegli)")
	// PTT tramite TCI: indirizzo del server al posto della porta seriale
	tciEd = widget.NewEntry()
	tciEd.SetText(c.TCIAddr)
	tciEd.SetPlaceHolder(core.DefaultTCIAddr)
	tciEd.OnChanged = func(s string) {
		update(func(c *core.Config) { c.TCIAddr = strings.TrimSpace(s) })
	}
	tciEd.OnSubmitted = func(string) { unfocus() }
	radio = widget.NewRadioGroup([]string{"RTS", "DTR", "TCI"}, func(s string) {
		if s == "" {
			return
		}
		dtr, tci := s == "DTR", s == "TCI"
		cur := snapshot()
		if dtr != cur.UseDTR || tci != cur.UseTCI {
			update(func(c *core.Config) { c.UseDTR, c.UseTCI = dtr, tci })
		}
		showPTTMode(tci)
		unfocus()
	})
	radio.Horizontal = true
	radio.Required = true
	switch {
	case c.UseTCI:
		radio.SetSelected("TCI")
	case c.UseDTR:
		radio.SetSelected("DTR")
	default:
		radio.SetSelected("RTS")
	}
	delayEd = newDelayEntry()
	delayEd.SetText(strconv.Itoa(c.DelayMs))
	delayEd.OnChanged = func(s string) {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, s)
		if digits != s {
			delayEd.SetText(digits)
			return
		}
		if v, err := strconv.Atoi(digits); err == nil && v > 300 {
			delayEd.SetText("300")
		}
	}
	delayLb := widget.NewLabel(tv("Ritardo (ms)"))
	row2 := container.NewHBox(
		widget.NewLabel("TX MIXER"), fixed(230, 38, selMixer),
		widget.NewLabel("PTT"), fixed(160, 38, container.NewStack(selCom, tciEd)),
		radio,
		delayLb, fixed(70, 38, delayEd),
	)

	// volume: cursore 0..100 con andamento logaritmico, a ogni avvio al massimo
	slider = widget.NewSlider(0, 100)
	slider.Step = 1
	slider.SetValue(100)
	slider.OnChangeEnded = func(v float64) {
		update(func(c *core.Config) { c.Volume = int(v) })
		unfocus()
	}
	selFilt = widget.NewSelect(filterOptions(), func(string) {
		if k := selFilt.SelectedIndex(); k >= 0 && k != snapshot().FilterMode {
			update(func(c *core.Config) { c.FilterMode = k })
		}
		unfocus()
	})
	selFilt.SetSelectedIndex(c.FilterMode)
	selComp = widget.NewSelect(compOptions(), func(string) {
		db := selComp.SelectedIndex()
		if db < 0 {
			return
		}
		if db > 0 {
			db += 2 // la prima voce è off, poi 3, 4... 13 dB
		}
		if db != snapshot().CompDB {
			update(func(c *core.Config) { c.CompDB = db })
		}
		unfocus()
	})
	if c.CompDB >= 3 {
		selComp.SetSelectedIndex(c.CompDB - 2)
	} else {
		selComp.SetSelectedIndex(0)
	}
	volLb := widget.NewLabel(tv("VOLUME"))
	row3 := container.NewBorder(nil, nil, volLb,
		container.NewHBox(fixedSel(150, 38, selFilt), fixedSel(190, 38, selComp)), slider)

	warnLb = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	warnLb.Importance = widget.DangerImportance
	warnLb.Truncation = fyne.TextTruncateEllipsis
	warnLb.Hide()

	statusLb = widget.NewLabel("")
	statusLb.Truncation = fyne.TextTruncateEllipsis
	selTheme = widget.NewSelect(themeOptions(), func(string) {
		if i := selTheme.SelectedIndex(); i >= 0 && ThemeNames[i] != snapshot().Theme {
			update(func(c *core.Config) { c.Theme = ThemeNames[i] })
			applyTheme(ThemeNames[i])
		}
		unfocus()
	})
	themeIdx := func() int {
		for i, n := range ThemeNames {
			if n == themeName(snapshot().Theme) {
				return i
			}
		}
		return 0
	}
	selTheme.SetSelectedIndex(themeIdx())
	selLang = widget.NewSelect(langOptions(), func(string) {
		if i := selLang.SelectedIndex(); i >= 0 && lang.Languages[i].Code != lang.Code() {
			code := lang.Languages[i].Code
			update(func(c *core.Config) { c.Lang = code })
			applyLang(code)
		}
		unfocus()
	})
	selLang.SetSelectedIndex(lang.Index(lang.Code()))
	langLb, themeLb := widget.NewLabel(tv("Lingua")), widget.NewLabel(tv("Colori"))
	helpBtn := newRBtn(tv("Help"), openHelp)
	row5 := container.NewHBox(layout.NewSpacer(), langLb, fixedSel(120, 38, selLang),
		themeLb, fixedSel(120, 38, selTheme), fixedBtn(80, 38, helpBtn))

	mainRetext = func() {
		mainWin.SetTitle(appTitle())
		fileBtn.SetText(tv("File WAV..."))
		helpBtn.SetText(tv("Help"))
		delayLb.SetText(tv("Ritardo (ms)"))
		volLb.SetText(tv("VOLUME"))
		langLb.SetText(tv("Lingua"))
		themeLb.SetText(tv("Colori"))
		cur := snapshot()
		selFilt.Options = filterOptions()
		selFilt.SetSelectedIndex(cur.FilterMode)
		selComp.Options = compOptions()
		selComp.SetSelectedIndex(max(0, cur.CompDB-2))
		selTheme.Options = themeOptions()
		selTheme.SetSelectedIndex(themeIdx())
		showChoice(selMixer, cur.TxMixer)
		showChoice(selCom, cur.Port)
		resizeMain()
		statusMu.Lock()
		kind, text := statusKind, statusText
		statusMu.Unlock()
		if kind == core.StatusNormal {
			text = readyText
		}
		if text != nil {
			setStatusF(kind, text)
		}
		if warnText != nil {
			setFit(warnLb, warnText())
		}
	}

	showPTTMode(c.UseTCI)
	return container.NewPadded(container.NewVBox(row1, row2, row3, warnLb, statusLb, row5))
}

// readyText: messaggio quando il programma non sta trasmettendo.
var readyText = func() string {
	return lang.F("Pronto - F1..F8 (%s+F1..F8 da altri programmi), Esc interrompe", hotkeyLabel)
}

var warnText func() string // avviso sui tasti globali, nil se non serve

// resizeMain adatta la finestra al contenuto (testi più lunghi, avviso).
func resizeMain() {
	m := mainWin.Content().MinSize()
	mainWin.Resize(fyne.NewSize(fyne.Max(900, m.Width), m.Height))
}

// themeName: schema salvato, oppure Notte se sconosciuto.
func themeName(s string) string {
	for _, n := range ThemeNames {
		if n == s {
			return n
		}
	}
	return "Notte"
}

// showPTTMode: con TCI si inserisce l'indirizzo del server al posto della
// porta seriale, e TX MIXER non serve (l'audio va alla radio tramite TCI).
func showPTTMode(tci bool) {
	if tci {
		selCom.Hide()
		tciEd.Show()
		selMixer.Disable()
	} else {
		tciEd.Hide()
		selCom.Show()
		selMixer.Enable()
	}
}

func showHotkeyWarning(text func() string) {
	warnText = text
	setFit(warnLb, text())
	warnLb.Show()
	resizeMain()
	go func() {
		// lampeggio per 3 secondi (testo acceso/spento ogni 250 ms), poi resta fisso
		for i := 0; i < 12; i++ {
			time.Sleep(250 * time.Millisecond)
			if i%2 == 0 {
				warnLb.SetText(" ")
			} else {
				setFit(warnLb, text())
			}
		}
		setFit(warnLb, text())
	}()
}

// ---------------------------------------------------------------- finestra memorie

func openMemWin() {
	unfocus()
	if memWin != nil {
		memWin.RequestFocus()
		return
	}
	c := snapshot()
	var tmp [8]string
	for i := range tmp {
		tmp[i] = store.Abs(c.Memories[i])
	}
	w := fyApp.NewWindow(lang.T("Memorie WAV (F1 - F8)"))
	memWin = w
	hint := widget.NewLabel(tv(playHint))
	hint.Truncation = fyne.TextTruncateEllipsis
	var plays, stops []*rbtn

	var names [8]*widget.Entry
	rows := container.NewVBox()
	lastDir := ""
	for i := 0; i < 8; i++ {
		i := i
		lbl := canvas.NewText(fmt.Sprintf("F%d", i+1), color.NRGBA{R: 0x20, G: 0x40, B: 0xC0, A: 0xFF})
		lbl.TextStyle = fyne.TextStyle{Bold: true}
		lbl.TextSize = 16
		names[i] = widget.NewEntry()
		names[i].SetText(filepath.Base(tmp[i]))
		if tmp[i] == "" {
			names[i].SetText("")
		}
		names[i].Disable()
		setFile := func(p string) {
			if _, err := core.LoadWav(p); err != nil {
				showError(err, w)
				return
			}
			tmp[i] = p
			lastDir = filepath.Dir(p)
			names[i].SetText(filepath.Base(p))
		}
		browse := newRBtn("...", func() {
			start := lastDir
			if start == "" && tmp[i] != "" {
				start = filepath.Dir(tmp[i])
			}
			if start == "" {
				if st, err := os.Stat(store.WavDir()); err == nil && st.IsDir() {
					start = store.WavDir()
				}
			}
			go chooseWav(w, i, start, setFile)
		})
		play := newRBtn(tv("Play"), func() { startPreview(i, tmp[i], hint) })
		stop := newRBtn(tv("Stop"), func() { previewGen.Add(1) })
		plays, stops = append(plays, play), append(stops, stop)
		rows.Add(container.NewBorder(nil, nil,
			container.NewGridWrap(fyne.NewSize(30, 36), container.NewCenter(lbl)),
			container.NewHBox(browse, play, stop), names[i]))
	}
	closeWin := func() {
		previewGen.Add(1)
		memWin, memRetext = nil, nil
		w.Close()
	}
	save := newRBtn(tv("Salva"), func() {
		stored, err := store.Import(tmp)
		if err != nil {
			showError(err, w)
			return
		}
		update(func(c *core.Config) { c.Memories = stored })
		closeWin()
		setStatus(core.StatusNormal, lang.T("Memorie salvate (file copiati nella cartella WAV)"))
	})
	save.minW = 90
	cancel := newRBtn(tv("Annulla"), closeWin)
	cancel.minW = 90
	bottom := container.NewBorder(nil, nil, nil, container.NewHBox(save, cancel), hint)
	w.SetContent(container.NewPadded(container.NewBorder(nil, bottom, nil, nil, rows)))
	memRetext = func() {
		w.SetTitle(lang.T("Memorie WAV (F1 - F8)"))
		for i := range plays {
			plays[i].SetText(tv("Play"))
			stops[i].SetText(tv("Stop"))
		}
		save.SetText(tv("Salva"))
		cancel.SetText(tv("Annulla"))
		setFit(hint, lang.T(playHint))
		w.Content().Refresh()
	}
	w.SetCloseIntercept(closeWin)
	w.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			closeWin()
		}
	})
	w.Resize(fyne.NewSize(620, 0))
	w.CenterOnScreen()
	w.Show()
}

const playHint = "Play: ascolto sull'uscita audio predefinita, senza PTT."

// showError: finestra d'errore. In italiano quella di Fyne, come sempre; nelle altre
// lingue titolo e testo tradotti (Fyne segue la lingua del sistema, non la nostra).
func showError(err error, w fyne.Window) {
	if lang.Code() == "it" {
		dialog.ShowError(err, w)
		return
	}
	r := []rune(err.Error())
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	l := widget.NewLabel(lang.Vis(string(r)))
	l.Alignment = fyne.TextAlignCenter
	dialog.ShowCustom(tv("Errore"), "OK", container.NewVBox(widget.NewIcon(theme.ErrorIcon()), l), w)
}

// chooseWav apre la finestra di scelta del file del sistema operativo; se non è
// disponibile (per esempio Linux senza zenity) usa quella interna.
func chooseWav(parent fyne.Window, i int, start string, set func(string)) {
	opts := []zenity.Option{
		zenity.Title(lang.F("Scegli il file WAV per F%d", i+1)),
		zenity.FileFilters{{Name: lang.T("File WAV"), Patterns: []string{"*.wav"}, CaseFold: true}},
	}
	if start != "" {
		opts = append(opts, zenity.Filename(start+string(os.PathSeparator)))
	}
	p, err := zenity.SelectFile(opts...)
	switch {
	case err == nil:
		set(p)
		return
	case errors.Is(err, zenity.ErrCanceled):
		return
	}
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		path := r.URI().Path()
		r.Close()
		set(path)
	}, parent)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".wav", ".WAV", ".Wav"}))
	if start != "" {
		if l, err := storage.ListerForURI(storage.NewFileURI(start)); err == nil {
			d.SetLocation(l)
		}
	}
	parent.Resize(fyne.NewSize(860, 620))
	d.Resize(fyne.NewSize(840, 600))
	d.Show()
}

func startPreview(i int, path string, hint *widget.Label) {
	if path == "" {
		setFit(hint, lang.F("F%d: nessun file", i+1))
		return
	}
	gen := previewGen.Add(1)
	go func() {
		pcm, err := core.LoadPrepared(path, snapshot())
		if err != nil {
			setFit(hint, err.Error())
			return
		}
		time.Sleep(40 * time.Millisecond) // lascia terminare un ascolto precedente
		if previewGen.Load() != gen {
			return
		}
		setFit(hint, lang.F("Ascolto F%d: %s", i+1, filepath.Base(path)))
		err = hwb.Play(pcm, "", func() bool { return previewGen.Load() != gen })
		switch {
		case err != nil:
			setFit(hint, err.Error())
		case previewGen.Load() == gen:
			setFit(hint, lang.T(playHint))
		}
	}()
}

// ---------------------------------------------------------------- help

func openHelp() {
	unfocus()
	if helpWin != nil {
		helpWin.RequestFocus()
		return
	}
	w := fyApp.NewWindow(lang.T("Help") + " - WavPTT")
	helpWin = w
	txt := newHelpView()
	scroll := container.NewVScroll(container.NewPadded(txt))
	closeWin := func() {
		helpWin, helpRetext = nil, nil
		w.Close()
	}
	btn := newRBtn(tv("Chiudi"), closeWin)
	btn.minW = 100
	w.SetContent(container.NewBorder(nil,
		container.NewPadded(container.NewHBox(layout.NewSpacer(), btn)), nil, nil,
		scroll))
	helpRetext = func() {
		w.SetTitle(lang.T("Help") + " - WavPTT")
		btn.SetText(tv("Chiudi"))
		txt.Refresh()
		w.Content().Refresh()
		scroll.Refresh()
	}
	w.SetCloseIntercept(closeWin)
	w.Resize(fyne.NewSize(720, 600))
	w.CenterOnScreen()
	w.Show()
}

// ---------------------------------------------------------------- main

func main() {
	store = core.Store{Dir: dataDir()}
	cfg = store.Load()
	cfg.Volume = 100 // il cursore del volume parte sempre dal massimo
	// lingua scelta nel menu; al primo avvio quella del sistema, se prevista
	if lang.Index(cfg.Lang) >= 0 {
		lang.Set(cfg.Lang)
	} else {
		lang.Set(systemLang())
	}

	fyApp = app.NewWithID("it.ic8tem.wavptt")
	fyApp.SetIcon(fyne.NewStaticResource("Icon.png", iconPNG))
	applyTheme(themeName(cfg.Theme))
	mainWin = fyApp.NewWindow(appTitle())
	mainWin.SetMaster()

	// senza sistema audio funziona ancora il TCI (l'audio va alla radio in rete)
	var hwErr error
	hwb, hwErr = newHW()
	if hwErr != nil {
		hwb = &hw{}
	}
	var backend core.Backend = hwb

	mainWin.SetContent(buildMain())
	eng = core.NewEngine(backend, store, snapshot, setStatus, setPlaying)
	go eng.Run()
	refreshLists()

	if dc, ok := mainWin.Canvas().(desktop.Canvas); ok {
		dc.SetOnKeyDown(func(k *fyne.KeyEvent) { handleKey(k) })
	}

	if hwErr != nil {
		setStatusF(core.StatusError, hwErr.Error)
	} else {
		setStatusF(core.StatusNormal, readyText)
	}

	fyApp.Lifecycle().SetOnStarted(func() {
		go func() {
			rel, warn := registerGlobalHotkeys(fire)
			releaseHotkeys = rel
			if warn != nil {
				readyText = func() string { return lang.T("Pronto - F1..F8 con la finestra attiva, Esc interrompe") }
				showHotkeyWarning(warn)
				if hwErr == nil {
					setStatusF(core.StatusNormal, readyText)
				}
			}
		}()
		go func() {
			for range time.Tick(3 * time.Second) {
				refreshLists()
			}
		}()
	})

	mainWin.SetCloseIntercept(func() {
		commitDelay()
		eng.Stop()
		previewGen.Add(1)
		for i := 0; i < 100 && eng.Busy(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		releaseHotkeys()
		hwb.close()
		fyApp.Quit()
	})

	resizeMain()
	mainWin.SetFixedSize(true)
	mainWin.CenterOnScreen()
	mainWin.ShowAndRun()
}
