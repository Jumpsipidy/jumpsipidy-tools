package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type phase int

const (
	phaseBoot phase = iota
	phaseMain
	phaseConfirm
	phaseRunning
)

const (
	tabApps = iota
	tabTweaks
	tabPresets
	tabDrivers
	tabTools
	tabExp
	tabSettings
	tabDebug
	nTabs
)

var tabNames = []string{"Apps", "Tweaks", "Presets", "Drivers", "Tools", "Experimental", "Settings", "Debug"}

type (
	tickMsg time.Time
	sysMsg  SysInfo
	scanMsg map[string]bool
	sudoMsg struct{ err error }
)

type row struct {
	header bool
	cat    string
	sub    string // on a header: a subgroup header inside cat
	set    *setting
	app    *App
	tw     *Tweak
	preset int // index into presets, -1 if none
}

type model struct {
	w, h, frame int
	phase       phase
	bootEnd     int

	sys       SysInfo
	sysReady  bool
	installed map[string]bool
	scanning  bool
	state     map[string]bool

	tab            int
	cursor, offset [nTabs]int
	open           map[string]bool // groups start closed
	expandAll      bool            // rows() ignores closed groups (for ticks inside closed groups)
	selApps        map[string]bool
	selTweaks      map[string]bool
	selPresets     map[int]bool
	search         string
	typing, help   bool

	pending     []Job
	jobs        []Job
	ch          chan any
	done        bool
	restoreDone bool

	log    []string
	logOff int
	note   string

	// clickable regions, filled while rendering
	tabX      [][2]int
	runBtn    [2]int
	okBtn     [3]int // x0, x1, y
	cancelBtn [3]int
}

// ---------- styles

var (
	cText   = lipgloss.Color("#E5E7EB")
	cDim    = lipgloss.Color("#6B7280")
	cFaint  = lipgloss.Color("#374151")
	cGreen  = lipgloss.Color("#4ADE80")
	cRed    = lipgloss.Color("#F87171")
	cYellow = lipgloss.Color("#FACC15")
	cCyan   = lipgloss.Color("#22D3EE")

	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sFaint  = lipgloss.NewStyle().Foreground(cFaint)
	sText   = lipgloss.NewStyle().Foreground(cText)
	sBold   = lipgloss.NewStyle().Foreground(cText).Bold(true)
	sGreen  = lipgloss.NewStyle().Foreground(cGreen)
	sRed    = lipgloss.NewStyle().Foreground(cRed)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sCyan   = lipgloss.NewStyle().Foreground(cCyan)
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	frameTime = 33 * time.Millisecond
	listTop   = 3 // header, tabs, divider
)

func newModel() *model {
	return &model{
		installed: map[string]bool{}, state: loadState(), open: map[string]bool{},
		selApps: map[string]bool{}, selTweaks: map[string]bool{}, selPresets: map[int]bool{},
		bootEnd: bootEndFrame(),
	}
}

func bootEndFrame() int {
	if cfg.SkipBoot {
		return 0
	}
	return bootInfoStart + len(infoLabels)*5 + 30
}

func tick() tea.Cmd {
	return tea.Tick(frameTime, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(tick(), func() tea.Msg { return sysMsg(detect()) })
}

func (m *model) addLog(format string, a ...any) {
	m.log = append(m.log, logf(format, a...))
	if len(m.log) > 3000 {
		m.log = m.log[len(m.log)-3000:]
	}
}

func waitFor(ch chan any) tea.Cmd { return func() tea.Msg { return <-ch } }

func (m *model) scan() tea.Cmd {
	m.scanning = true
	s := m.sys
	return func() tea.Msg { return scanMsg(scanInstalled(s)) }
}

// ---------- update

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		m.frame++
		if m.phase == phaseBoot && m.sysReady && m.frame >= m.bootEnd {
			m.phase = phaseMain
		}
		return m, tick()
	case sysMsg:
		m.sys, m.sysReady = SysInfo(msg), true
		m.addLog("system: %s | %s | %s | pm=%s flatpak=%v admin=%v", m.sys.OS, m.sys.CPU, m.sys.GPU, m.sys.PM, m.sys.HasFlatpak, m.sys.Admin)
		return m, m.scan()
	case scanMsg:
		m.installed, m.scanning = msg, false
		n := 0
		for _, v := range msg {
			if v {
				n++
			}
		}
		m.addLog("scan: %d catalog apps already installed", n)
	case sudoMsg:
		if msg.err != nil {
			m.phase, m.note = phaseMain, "sudo failed, nothing was run"
			m.addLog("sudo -v failed: %v", msg.err)
			return m, nil
		}
		return m, m.start()
	case jobStartMsg:
		j := &m.jobs[msg.i]
		j.State, j.Started = jobRunning, time.Now()
		m.addLog("▶ %s", j.Name)
		return m, waitFor(m.ch)
	case jobViaMsg:
		m.jobs[msg.i].Via, m.jobs[msg.i].Pct = msg.via, -1
		return m, waitFor(m.ch)
	case jobLineMsg:
		j := &m.jobs[msg.i]
		j.Last = msg.line
		if p, ok := parseProgress(msg.line); ok {
			j.Pct = p
		}
		m.addLog("  %s", msg.line)
		return m, waitFor(m.ch)
	case jobDoneMsg:
		m.finishJob(msg.i, msg.err)
		return m, waitFor(m.ch)
	case allDoneMsg:
		m.done = true
		if dryRun {
			return m, nil // dry run must not record fake ON states
		}
		if err := saveState(m.state); err != nil {
			m.addLog("could not save state: %v", err)
		}
		return m, m.scan()
	case tea.KeyMsg:
		return m.key(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	}
	return m, nil
}

func (m *model) finishJob(i int, err error) {
	j := &m.jobs[i]
	j.Took = time.Since(j.Started)
	if err != nil {
		j.State = jobFailed
		m.addLog("✗ %s: %v", j.Name, err)
		return
	}
	j.State, j.Pct = jobOK, 100
	m.addLog("✓ %s (%s)", j.Name, j.Took.Round(time.Second))
	switch j.Kind {
	case "app":
		m.installed[j.Key] = true
		delete(m.selApps, j.Key)
	case "apply":
		m.state[j.Key] = true
		delete(m.selTweaks, j.Key)
	case "revert":
		delete(m.state, j.Key)
		delete(m.selTweaks, j.Key)
	case "tool":
		delete(m.selTweaks, j.Key)
	case "prep":
		if j.Key == "restore" {
			m.restoreDone = true
		}
	}
}

func (m *model) start() tea.Cmd {
	m.jobs, m.pending, m.done, m.phase = m.pending, nil, false, phaseRunning
	m.ch = make(chan any, 512)
	go runJobs(m.jobs, m.sys, m.ch)
	return waitFor(m.ch)
}

func (m *model) confirm() tea.Cmd {
	needSudo := false
	for _, j := range m.pending {
		needSudo = needSudo || j.Root
	}
	if needSudo && runtime.GOOS != "windows" && !m.sys.Admin && !dryRun {
		// shortcut: sudo's cached login lasts ~15 min; very long batches may need a second run.
		c := exec.Command("sh", "-c", `printf '\n  \033[1;36mjumpsipidy tools\033[0m needs your password for this:\n\n'; sudo -v`)
		return tea.ExecProcess(c, func(err error) tea.Msg { return sudoMsg{err} })
	}
	return m.start()
}

// ---------- rows

func (m *model) osTweaks() []*Tweak {
	var out []*Tweak
	for i := range tweaks {
		if tweaks[i].OS == runtime.GOOS && needOK(tweaks[i].Need, m.sys.Tags) {
			out = append(out, &tweaks[i])
		}
	}
	return out
}

func (m *model) match(name, desc string) bool {
	q := strings.ToLower(m.search)
	return q == "" || strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(desc), q)
}

func (m *model) rows() []row {
	var rs []row
	appRows := func(cat string) []row {
		var items []row
		for i := range apps {
			a := &apps[i]
			if _, ok := appJob(*a, m.sys, false); ok && a.Cat == cat && needOK(a.Need, m.sys.Tags) && m.match(a.Name, a.Desc) {
				items = append(items, row{cat: cat, sub: a.Sub, app: a, preset: -1})
			}
		}
		return items
	}
	// bySub makes each Sub of a tweak category its own group (Drivers, Experimental)
	bySub := func(cat string) {
		var subs []string
		items := map[string][]row{}
		for _, t := range m.osTweaks() {
			if t.Cat == cat && m.match(t.Name, t.Desc) {
				if _, ok := items[t.Sub]; !ok {
					subs = append(subs, t.Sub)
				}
				items[t.Sub] = append(items[t.Sub], row{cat: t.Sub, tw: t, preset: -1})
			}
		}
		slices.SortStableFunc(subs, func(a, b string) int { return subRank(a) - subRank(b) })
		for _, sub := range subs {
			rs = m.group(rs, sub, items[sub])
		}
	}
	switch m.tab {
	case tabApps:
		var ess []row
		for _, name := range essentials {
			for i := range apps {
				if a := &apps[i]; a.Name == name && needOK(a.Need, m.sys.Tags) && m.match(a.Name, a.Desc) {
					if _, ok := appJob(*a, m.sys, false); ok {
						ess = append(ess, row{cat: appCats[0], app: a, preset: -1})
					}
				}
			}
		}
		rs = m.group(rs, appCats[0], ess)
		for _, cat := range appCats[1 : len(appCats)-1] {
			rs = m.group(rs, cat, appRows(cat))
		}
	case tabTweaks:
		for _, cat := range tweakCats[:len(tweakCats)-1] {
			var items []row
			for _, t := range m.osTweaks() {
				if t.Cat == cat && m.match(t.Name, t.Desc) {
					items = append(items, row{cat: cat, tw: t, preset: -1})
				}
			}
			rs = m.group(rs, cat, items)
		}
	case tabDrivers:
		bySub("Drivers")
	case tabTools:
		bySub("Tools")
	case tabExp:
		bySub("Experimental")
		items := appRows("Beta & nightly")
		for i := range items {
			items[i].cat, items[i].sub = "Beta & nightly apps", ""
		}
		rs = m.group(rs, "Beta & nightly apps", items)
	case tabSettings:
		for i := range settingsList {
			if st := &settingsList[i]; st.OS == "" || st.OS == runtime.GOOS {
				rs = append(rs, row{set: st, preset: -1})
			}
		}
	case tabPresets:
		for i, p := range presets {
			if len(m.presetTweaks(i)) > 0 && m.match(p.Name, p.Desc) {
				rs = append(rs, row{preset: i})
			}
		}
	}
	return rs
}

// group adds a category header, then its items with a subgroup header wherever Sub changes.
func (m *model) group(rs []row, cat string, items []row) []row {
	if len(items) == 0 {
		return rs
	}
	rs = append(rs, row{header: true, cat: cat, preset: -1})
	if !m.open[cat] && m.search == "" && !m.expandAll {
		return rs
	}
	last := ""
	for _, it := range items {
		if it.sub != "" && it.sub != last {
			rs = append(rs, row{header: true, cat: cat, sub: it.sub, preset: -1})
		}
		last = it.sub
		rs = append(rs, it)
	}
	return rs
}

var subOrder = []string{"Check", "Graphics", "CPU & firmware", "Runtimes & codecs", "Maintenance", "Disk cleanup", "Repair", "Network", "Risky FPS tweaks", "Updates", "Remove AI & bloat"}

// subRank orders subgroups; unknown ones (like "Other") go last.
func subRank(s string) int {
	if i := slices.Index(subOrder, s); i >= 0 {
		return i
	}
	return len(subOrder)
}

func (m *model) presetTweaks(i int) []*Tweak {
	want := map[string]bool{}
	for _, id := range presets[i].Tweaks {
		want[id] = true
	}
	var out []*Tweak
	for _, t := range m.osTweaks() {
		if want[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

func (m *model) catItems(cat, sub string) []row {
	saved := m.open[cat]
	m.open[cat] = true
	defer func() { m.open[cat] = saved }()
	var out []row
	for _, r := range m.rows() {
		if !r.header && r.cat == cat && (sub == "" || r.sub == sub) {
			out = append(out, r)
		}
	}
	return out
}

func (m *model) isSel(r row) bool {
	switch {
	case r.app != nil:
		return m.selApps[r.app.Name]
	case r.tw != nil:
		return m.selTweaks[r.tw.ID]
	case r.preset >= 0:
		return m.selPresets[r.preset]
	}
	return false
}

func (m *model) setSel(r row, v bool) {
	set := func(mp map[string]bool, k string) {
		if v {
			mp[k] = true
		} else {
			delete(mp, k)
		}
	}
	switch {
	case r.app != nil:
		set(m.selApps, r.app.Name)
	case r.tw != nil:
		set(m.selTweaks, r.tw.ID)
	case r.preset >= 0:
		if v {
			m.selPresets[r.preset] = true
		} else {
			delete(m.selPresets, r.preset)
		}
	}
}

func (m *model) toggle(r row) {
	if !r.header {
		m.setSel(r, !m.isSel(r))
		return
	}
	items := m.catItems(r.cat, r.sub)
	all := true
	for _, it := range items {
		all = all && m.isSel(it)
	}
	for _, it := range items {
		m.setSel(it, !all)
	}
}

// allRows is rows() with every group open, so ticks inside closed groups still count.
func (m *model) allRows() []row {
	m.expandAll = true
	defer func() { m.expandAll = false }()
	return m.rows()
}

func (m *model) selCount() int {
	return len(m.picked())
}

// picked returns the ticked rows of this tab, each app/tweak once (Essentials repeats apps).
func (m *model) picked() []row {
	var out []row
	seen := map[any]bool{}
	for _, r := range m.allRows() {
		var k any = r.preset
		if r.app != nil {
			k = r.app
		} else if r.tw != nil {
			k = r.tw
		}
		if !r.header && m.isSel(r) && !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

// ---------- jobs from selection

func (m *model) buildJobs() []Job {
	rs := m.rows()
	picked := m.picked()
	if len(picked) == 0 && m.cursor[m.tab] < len(rs) && !rs[m.cursor[m.tab]].header {
		picked = []row{rs[m.cursor[m.tab]]}
	}
	var jobs []Job
	seen := map[string]bool{}
	for _, r := range picked {
		switch {
		case r.app != nil:
			if j, ok := appJob(*r.app, m.sys, m.installed[r.app.Name]); ok {
				jobs = append(jobs, j)
			}
		case r.tw != nil:
			jobs = append(jobs, tweakJob(*r.tw, m.state[r.tw.ID]))
		case r.preset >= 0:
			for _, t := range m.presetTweaks(r.preset) {
				if !m.state[t.ID] && !seen[t.ID] {
					seen[t.ID] = true
					jobs = append(jobs, tweakJob(*t, false))
				}
			}
		}
	}
	var prep []Job
	for _, j := range jobs {
		if txt := jobText(j); m.sys.PM == "apt" && j.Root && (strings.Contains(txt, "$PMI") || strings.Contains(txt, "$PMUP")) {
			prep = append(prep, Job{Name: "Refresh package lists", Kind: "prep", Script: "$SUDO apt-get update", Root: true, Pct: -1})
			break
		}
	}
	for _, j := range jobs {
		if runtime.GOOS == "windows" && !m.restoreDone && (j.Kind == "apply" || j.Kind == "revert") {
			for _, t := range tweaks {
				if t.ID == "w-restore" {
					r := tweakJob(t, false)
					r.Name, r.Kind, r.Key = "Safety: create a restore point", "prep", "restore"
					prep = append(prep, r)
				}
			}
			break
		}
	}
	return append(prep, jobs...)
}

func jobText(j Job) string {
	t := j.Script
	for _, st := range j.Steps {
		t += "\n" + st.Script
	}
	return t
}

func (m *model) quickTool(id string) {
	for _, t := range tweaks {
		if t.ID == id {
			m.pending, m.phase = []Job{tweakJob(t, false)}, phaseConfirm
		}
	}
}

// ---------- input

func (m *model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		cancelApp()
		return m, tea.Quit
	}
	switch m.phase {
	case phaseBoot:
		if m.sysReady {
			m.phase = phaseMain
		}
		return m, nil
	case phaseConfirm:
		switch s {
		case "enter", "y":
			return m, m.confirm()
		case "esc", "n", "q":
			m.pending, m.phase = nil, phaseMain
		}
		return m, nil
	case phaseRunning:
		if m.done && (s == "enter" || s == "esc" || s == "q" || s == " ") {
			m.phase = phaseMain
		}
		if m.done && s == "r" {
			m.pending = nil
			for _, j := range m.jobs {
				if j.State == jobFailed {
					j.State, j.Pct, j.Last, j.Via = jobQueued, -1, "", ""
					m.pending = append(m.pending, j)
				}
			}
			if len(m.pending) > 0 {
				m.phase = phaseConfirm
			}
		}
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	if m.typing {
		switch k.Type {
		case tea.KeyEsc:
			m.typing, m.search = false, ""
		case tea.KeyEnter:
			m.typing = false
		case tea.KeyBackspace:
			if r := []rune(m.search); len(r) > 0 {
				m.search = string(r[:len(r)-1])
			}
		case tea.KeySpace:
			m.search += " "
		case tea.KeyRunes:
			m.search += string(k.Runes)
		}
		m.cursor[m.tab] = 0
		return m, nil
	}

	rs := m.rows()
	cur := &m.cursor[m.tab]
	m.note = ""
	switch s {
	case "q":
		cancelApp()
		return m, tea.Quit
	case "?":
		m.help = true
	case "tab", "L":
		m.tab = (m.tab + 1) % len(tabNames)
	case "shift+tab", "H":
		m.tab = (m.tab + len(tabNames) - 1) % len(tabNames)
	case "1", "2", "3", "4", "5", "6", "7", "8":
		m.tab = int(s[0] - '1')
	case "d":
		m.tab = tabDebug
	case "up", "k":
		if m.tab == tabDebug {
			m.logOff++
		} else if *cur > 0 {
			*cur--
		}
	case "down", "j":
		if m.tab == tabDebug {
			m.logOff = max(0, m.logOff-1)
		} else if *cur < len(rs)-1 {
			*cur++
		}
	case "pgup", "ctrl+u":
		if m.tab == tabDebug {
			m.logOff += m.listH()
		} else {
			*cur = max(0, *cur-m.listH())
		}
	case "pgdown", "ctrl+d":
		if m.tab == tabDebug {
			m.logOff = max(0, m.logOff-m.listH())
		} else {
			*cur = min(len(rs)-1, *cur+m.listH())
		}
	case "home", "g":
		*cur, m.logOff = 0, len(m.log)
	case "end", "G":
		*cur, m.logOff = max(0, len(rs)-1), 0
	case "left", "h":
		if *cur < len(rs) && rs[*cur].cat != "" {
			m.open[rs[*cur].cat] = false
			for i, r := range m.rows() {
				if r.header && r.cat == rs[*cur].cat {
					*cur = i
				}
			}
		}
	case "right", "l":
		if *cur < len(rs) && rs[*cur].header {
			m.open[rs[*cur].cat] = true
		}
	case " ", "x":
		if *cur < len(rs) && rs[*cur].set != nil {
			m.cycle(rs[*cur].set)
		} else if *cur < len(rs) {
			m.toggle(rs[*cur])
			if !rs[*cur].header && *cur < len(rs)-1 {
				*cur++ // tick and move on, like a checklist
			}
		}
	case "a":
		for _, r := range rs {
			if !r.header {
				m.setSel(r, true)
			}
		}
	case "n":
		for _, r := range rs {
			if !r.header {
				m.setSel(r, false)
			}
		}
	case "/":
		m.typing, m.search = true, ""
	case "esc":
		m.search = ""
	case "u":
		if runtime.GOOS == "windows" {
			m.quickTool("w-updateall")
		} else {
			m.quickTool("l-update")
		}
	case "r":
		return m, m.scan()
	case "enter":
		return m, m.enter()
	}
	if c := len(m.rows()); *cur >= c {
		*cur = max(0, c-1)
	}
	return m, nil
}

func (m *model) cycle(st *setting) {
	st.next()
	if err := saveSettings(); err != nil {
		m.note = "could not save settings: " + err.Error()
	}
}

func (m *model) enter() tea.Cmd {
	if m.tab == tabDebug {
		return nil
	}
	if rs := m.rows(); m.tab == tabSettings && m.cursor[m.tab] < len(rs) {
		m.cycle(rs[m.cursor[m.tab]].set)
		return nil
	}
	m.pending = m.buildJobs()
	if len(m.pending) == 0 {
		m.note = "nothing to do: tick something with Space first"
		if m.tab == tabPresets {
			m.note = "nothing to do: every tweak in that preset is already ON"
		}
		return nil
	}
	m.phase = phaseConfirm
	return nil
}

func (m *model) mouse(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	wheel := e.Button == tea.MouseButtonWheelUp || e.Button == tea.MouseButtonWheelDown
	if e.Action != tea.MouseActionPress && !wheel {
		return m, nil
	}
	up := e.Button == tea.MouseButtonWheelUp
	switch m.phase {
	case phaseBoot:
		if m.sysReady {
			m.phase = phaseMain
		}
		return m, nil
	case phaseConfirm:
		if e.Y == m.okBtn[2] && e.X >= m.okBtn[0] && e.X < m.okBtn[1] {
			return m, m.confirm()
		}
		if e.Y == m.cancelBtn[2] && e.X >= m.cancelBtn[0] && e.X < m.cancelBtn[1] {
			m.pending, m.phase = nil, phaseMain
		}
		return m, nil
	case phaseRunning:
		if m.done && !wheel {
			m.phase = phaseMain
		}
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	if wheel {
		if up {
			return m.key(tea.KeyMsg{Type: tea.KeyUp})
		}
		return m.key(tea.KeyMsg{Type: tea.KeyDown})
	}
	if e.Button != tea.MouseButtonLeft {
		return m, nil
	}
	if e.Y == 1 {
		for i, x := range m.tabX {
			if e.X >= x[0] && e.X < x[1] {
				m.tab = i
			}
		}
		return m, nil
	}
	if e.Y == m.h-2 && e.X >= m.runBtn[0] && e.X < m.runBtn[1] {
		return m, m.enter()
	}
	if e.Y >= listTop && e.Y < listTop+m.listH() && m.tab != tabDebug {
		rs := m.rows()
		i := m.offset[m.tab] + e.Y - listTop
		if i < len(rs) {
			m.cursor[m.tab] = i
			if rs[i].set != nil {
				m.cycle(rs[i].set)
			} else if rs[i].header && rs[i].sub == "" {
				m.open[rs[i].cat] = !m.open[rs[i].cat]
			} else {
				m.toggle(rs[i])
			}
		}
	}
	return m, nil
}

// ---------- view

func (m *model) listH() int { return max(1, m.h-listTop-3) } // detail, status, hints

func (m *model) View() string {
	if m.w == 0 {
		return ""
	}
	if m.w < 60 || m.h < 18 {
		return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center,
			gradText("jumpsipidy tools", m.frame, true)+"\n"+sDim.Render(fmt.Sprintf("make the window bigger (%dx%d, need 60x18)", m.w, m.h)))
	}
	switch m.phase {
	case phaseBoot:
		return m.viewBoot()
	case phaseRunning:
		return m.frameView(m.viewJobs())
	}
	base := m.frameView(m.viewTab())
	if m.phase == phaseConfirm {
		return m.overlay(m.viewConfirm())
	}
	if m.help {
		return m.overlay(m.viewHelp())
	}
	return base
}

// overlay draws a centered box on a dimmed background.
func (m *model) overlay(box string) string {
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceChars("·"), lipgloss.WithWhitespaceForeground(cFaint))
}

const bootInfoStart = 48

var infoLabels = []string{"OS", "Kernel", "CPU", "GPU", "Driver", "Type", "RAM", "Disk", "Packages", "Access"}

func (m *model) infoValues() []string {
	s := m.sys
	pm := s.PM
	switch {
	case runtime.GOOS == "windows" && pm == "":
		pm = sYellow.Render("winget missing: use Tools → Install / repair winget")
	case runtime.GOOS != "windows":
		if pm == "" {
			pm = "no supported package manager"
		}
		if s.HasFlatpak {
			pm += " + flatpak"
		} else {
			pm += " (flatpak gets installed when needed)"
		}
		if s.AUR != "" {
			pm += " + AUR (" + s.AUR + ")"
		}
	case s.Tags["choco"]:
		pm += " + chocolatey"
	}
	access := "user (will ask for sudo when needed)"
	if runtime.GOOS == "windows" {
		access = sYellow.Render("not admin: some tweaks will fail")
	}
	if s.Admin {
		access = sGreen.Render("administrator")
	}
	return []string{orUnknown(s.OS), orUnknown(s.Kernel), fmt.Sprintf("%s (%d threads)", orUnknown(s.CPU), s.Cores),
		orUnknown(s.GPU), orUnknown(s.Driver), s.Type, orUnknown(s.RAM), orUnknown(s.Disk), pm, access}
}

func (m *model) viewBoot() string {
	f := m.frame
	var b strings.Builder
	if m.w >= logoWidth()+4 {
		b.WriteString(renderLogo(f, false))
	} else {
		b.WriteString(gradText("JUMPSIPIDY", f, true))
	}
	b.WriteString("\n\n")
	sub := "T   O   O   L   S"
	b.WriteString(gradText(cut(sub, (f-36)*2), f+20, true) + "\n")
	tag := "fresh install? jump in."
	b.WriteString(sDim.Render(cut(tag, (f-42)*2)) + "\n\n")

	vals := m.infoValues()
	for i, label := range infoLabels {
		at := bootInfoStart + i*5
		switch {
		case f < at:
			b.WriteString("\n")
		case f < at+5 || !m.sysReady:
			b.WriteString(sCyan.Render(spinner[f%len(spinner)]) + sDim.Render(fmt.Sprintf("  detecting %s...", strings.ToLower(label))) + "\n")
		default:
			b.WriteString(sGreen.Render("✓") + "  " + sBold.Render(fmt.Sprintf("%-9s", label)) + ansi.Truncate(vals[i], m.w-16, "…") + "\n")
		}
	}
	b.WriteString("\n")
	barStart := bootInfoStart + len(infoLabels)*5
	p := clamp(float64(f-barStart)/25, 0, 1)
	if f >= barStart {
		label := "configuring"
		if p >= 1 {
			label = "ready"
		}
		b.WriteString(sDim.Render(fmt.Sprintf("%-12s", label)) + bar(50, p, f) + sText.Render(fmt.Sprintf(" %3.0f%%", p*100)))
	}
	b.WriteString("\n\n" + sFaint.Render("press any key to skip"))
	content := lipgloss.NewStyle().Width(min(m.w-2, max(logoWidth(), 70))).Render(b.String())
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, content)
}

func cut(s string, n int) string {
	r := []rune(s)
	return string(r[:max(0, min(len(r), n))])
}

// bar draws a gradient progress bar; p < 0 means unknown (a glowing block slides back and forth).
func bar(w int, p float64, frame int) string {
	var b strings.Builder
	if p < 0 {
		pos := frame % (2 * w)
		if pos >= w {
			pos = 2*w - pos - 1
		}
		for i := 0; i < w; i++ {
			if d := i - pos; d >= -3 && d <= 3 {
				b.WriteString(lipgloss.NewStyle().Foreground(grad(i, frame)).Render("━"))
			} else {
				b.WriteString(sFaint.Render("━"))
			}
		}
		return b.String()
	}
	fill := int(p * float64(w))
	for i := 0; i < w; i++ {
		if i < fill {
			b.WriteString(lipgloss.NewStyle().Foreground(grad(i, frame)).Render("━"))
		} else if i == fill {
			b.WriteString(sDim.Render("╺"))
		} else {
			b.WriteString(sFaint.Render("─"))
		}
	}
	return b.String()
}

func pad(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return ansi.Truncate(s, w, "")
}

// frameView wraps content with the header, tabs, divider, status line and key hints.
func (m *model) frameView(content []string) string {
	f := m.frame
	var lines []string

	left := " " + gradText("◢◤ JUMPSIPIDY TOOLS", f, true)
	sys := strings.Fields(m.sys.OS)
	right := sDim.Render(strings.Join(sys[:min(3, len(sys))], " ") + " · " + orUnknown(m.sys.PM) + " ")
	if dryRun {
		right = sYellow.Render("DRY RUN ") + right
	}
	lines = append(lines, pad(left, m.w-lipgloss.Width(right))+right)

	var tabs strings.Builder
	tabs.WriteString(" ")
	x := 1
	m.tabX = m.tabX[:0]
	for i, n := range tabNames {
		label := fmt.Sprintf(" %d %s ", i+1, n)
		var r string
		if i == m.tab {
			r = lipgloss.NewStyle().Background(grad(i*8, f)).Foreground(lipgloss.Color("#0B0B12")).Bold(true).Render(label)
		} else {
			r = sDim.Render(label)
		}
		m.tabX = append(m.tabX, [2]int{x, x + len(label)})
		x += len(label) + 1
		tabs.WriteString(r + " ")
	}
	if m.scanning {
		tabs.WriteString(sCyan.Render(spinner[f%len(spinner)]) + sDim.Render(" scanning installed apps"))
	}
	lines = append(lines, tabs.String())

	// divider with a comet running along it
	var div strings.Builder
	pos := (f * 2) % (m.w + 30)
	for i := 0; i < m.w; i++ {
		if d := pos - i; d >= 0 && d < 14 {
			div.WriteString(lipgloss.NewStyle().Foreground(grad(i, f)).Render("━"))
		} else {
			div.WriteString(sFaint.Render("─"))
		}
	}
	lines = append(lines, div.String())

	for i := 0; i < m.listH()+1; i++ { // +1 = detail line
		l := ""
		if i < len(content) {
			l = content[i]
		}
		lines = append(lines, pad(l, m.w))
	}

	// status line with a clickable run button
	var status string
	m.runBtn = [2]int{}
	switch {
	case m.phase == phaseRunning && m.done:
		status = " " + sGreen.Render("Enter / click to go back")
	case m.phase == phaseRunning:
		status = " " + sCyan.Render(spinner[f%len(spinner)]) + sDim.Render(" working, please wait (Ctrl+C aborts)")
	case m.typing:
		cursor := " "
		if f/12%2 == 0 {
			cursor = "█"
		}
		status = " " + sCyan.Render("/ ") + sText.Render(m.search+cursor) + sDim.Render("   Enter keep · Esc clear")
	case m.tab == tabDebug:
		status = " " + sDim.Render(fmt.Sprintf("log %d lines · ↑↓ PgUp PgDn scroll · file: %s", len(m.log), logPath()))
	default:
		n := m.selCount()
		verb := map[int]string{tabApps: "INSTALL", tabTweaks: "APPLY", tabPresets: "APPLY", tabDrivers: "INSTALL", tabTools: "RUN", tabExp: "APPLY", tabSettings: "SAVED"}[m.tab]
		btn := fmt.Sprintf(" ▶ %s ", verb)
		if n > 0 {
			btn = fmt.Sprintf(" ▶ %s %d ", verb, n)
		}
		m.runBtn = [2]int{1, 1 + lipgloss.Width(btn)}
		bg := grad(0, f)
		if n == 0 {
			bg = cFaint
		}
		status = " " + lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color("#0B0B12")).Bold(true).Render(btn)
		if m.search != "" {
			status += sCyan.Render("  filter: " + m.search)
		}
		if m.note != "" {
			status += "  " + sYellow.Render(m.note)
		}
	}
	lines = append(lines, pad(status, m.w))
	hints := " ↑↓ move  Space tick  Enter run  ←→ fold  Tab/1-8 tabs  / search  a all  n none  u update all  r rescan  ? help  q quit"
	lines = append(lines, sFaint.Render(ansi.Truncate(hints, m.w, "…")))
	return strings.Join(lines, "\n")
}

func (m *model) viewTab() []string {
	if m.tab == tabDebug {
		return m.viewDebug()
	}
	rs := m.rows()
	h := m.listH()
	cur := m.cursor[m.tab]
	off := &m.offset[m.tab]
	if cur < *off {
		*off = cur
	}
	if cur >= *off+h {
		*off = cur - h + 1
	}
	*off = max(0, min(*off, len(rs)-h))
	var out []string
	if len(rs) == 0 {
		out = append(out, "", "   "+sDim.Render("nothing here for this OS / search"))
	}
	for i := *off; i < min(len(rs), *off+h); i++ {
		out = append(out, m.viewRow(rs[i], i == cur))
	}
	for len(out) < h {
		out = append(out, "")
	}
	detail := ""
	if cur < len(rs) {
		detail = m.detail(rs[cur])
	}
	return append(out, " "+sFaint.Render("│ ")+sDim.Render(ansi.Truncate(detail, m.w-4, "…")))
}

func (m *model) viewRow(r row, active bool) string {
	f := m.frame
	mark := "  "
	if active {
		mark = lipgloss.NewStyle().Foreground(grad(0, f*2)).Render("▌") + " "
	}
	if r.set != nil {
		name := sText.Render(pad(r.set.Name, 40))
		if active {
			name = gradText(pad(r.set.Name, 40), f, true)
		}
		return pad(mark+name+sDim.Render(ansi.Truncate(r.set.Desc, max(0, m.w-62), "…")), m.w-15) + " " + sCyan.Render("◀ "+r.set.val()+" ▶")
	}
	if r.header && r.sub != "" {
		n := 0
		items := m.catItems(r.cat, r.sub)
		for _, it := range items {
			if m.isSel(it) {
				n++
			}
		}
		t := sDim.Render("   ┄ "+r.sub) + sFaint.Render(fmt.Sprintf(" %d", len(items)))
		if active {
			t = "   " + gradText("┄ "+r.sub, f, false)
		}
		if n > 0 {
			t += sGreen.Render(fmt.Sprintf(" · %d ticked", n))
		}
		return mark + t
	}
	if r.header {
		arrow := "▾"
		if !m.open[r.cat] && m.search == "" {
			arrow = "▸"
		}
		items := m.catItems(r.cat, "")
		n := 0
		for _, it := range items {
			if m.isSel(it) {
				n++
			}
		}
		name := sBold.Render(arrow + " " + r.cat)
		if active {
			name = gradText(arrow+" "+r.cat, f, true)
		}
		extra := sDim.Render(fmt.Sprintf("  %d", len(items)))
		if n > 0 {
			extra += sGreen.Render(fmt.Sprintf("  · %d ticked", n))
		}
		return mark + name + extra
	}
	check := sFaint.Render("○")
	if m.isSel(r) {
		check = sGreen.Render("◉")
	}
	var name, desc, badge string
	indent := "  "
	switch {
	case r.app != nil:
		name, desc = r.app.Name, r.app.Desc
		switch {
		case m.installed[r.app.Name]:
			badge = sGreen.Render("✓ installed")
		case m.scanning:
			badge = sFaint.Render("…")
		default:
			badge = sFaint.Render(m.method(*r.app))
		}
	case r.tw != nil:
		name, desc = r.tw.Name, r.tw.Desc
		if m.tab == tabTools {
			indent = ""
		}
		on := m.state[r.tw.ID]
		switch {
		case r.tw.Cat == "Tools" || r.tw.Cat == "Drivers":
			badge = sCyan.Render("▶ run")
		case !r.tw.Toggle():
			badge = sYellow.Render("⚠ one-way")
			if on {
				badge = sGreen.Render("✓ done")
			}
		case on && m.isSel(r):
			badge = sGreen.Render("● ON") + sYellow.Render(" → OFF")
		case on:
			badge = sGreen.Render("● ON")
		case r.tw.Reboot:
			badge = sDim.Render("○ OFF") + sFaint.Render(" ⟳")
		case m.isSel(r):
			badge = sDim.Render("○ OFF") + sGreen.Render(" → ON")
		default:
			badge = sDim.Render("○ OFF")
		}
	case r.preset >= 0:
		p := presets[r.preset]
		ts := m.presetTweaks(r.preset)
		on := 0
		for _, t := range ts {
			if m.state[t.ID] {
				on++
			}
		}
		indent, name, desc = "", "◆ "+p.Name, p.Desc
		badge = sDim.Render(fmt.Sprintf("%d/%d on", on, len(ts)))
		if on == len(ts) {
			badge = sGreen.Render("✓ all on")
		}
	}
	nameW := 34
	if active {
		name = gradText(pad(ansi.Truncate(name, nameW, "…"), nameW), f, true)
	} else {
		name = sText.Render(pad(ansi.Truncate(name, nameW, "…"), nameW))
	}
	left := mark + indent + check + " " + name + " "
	descW := m.w - lipgloss.Width(left) - 16
	return pad(left+sDim.Render(ansi.Truncate(desc, max(0, descW), "…")), m.w-15) + " " + badge
}

func (m *model) method(a App) string {
	j, _ := appJob(a, m.sys, false)
	if len(j.Steps) == 0 {
		return ""
	}
	l, _, _ := strings.Cut(j.Steps[0].Label, " ")
	if len(j.Steps) > 1 {
		l += fmt.Sprintf(" +%d", len(j.Steps)-1)
	}
	return l
}

func (m *model) detail(r row) string {
	switch {
	case r.header:
		if r.sub != "" {
			return "Space ticks everything in " + r.sub
		}
		return "→ / click opens the group · ← closes it · Space ticks everything in it"
	case r.set != nil:
		return r.set.Desc + " · Space / Enter / click changes it"
	case r.app != nil:
		a := r.app
		j, _ := appJob(*a, m.sys, false)
		var tries []string
		for _, st := range j.Steps {
			tries = append(tries, st.Label)
		}
		src := "tries " + strings.Join(tries, " → ")
		state := "not installed"
		if m.installed[a.Name] {
			state = "installed, Enter updates it to the latest version"
		}
		return fmt.Sprintf("%s — %s · %s · %s", a.Name, a.Desc, src, state)
	case r.tw != nil:
		t := r.tw
		extra := ""
		if t.Root {
			extra = " · needs sudo"
		}
		if !t.Toggle() && t.Cat != "Tools" && t.Cat != "Drivers" {
			extra += " · can't be undone automatically"
		}
		return t.Desc + extra
	case r.preset >= 0:
		var names []string
		for _, t := range m.presetTweaks(r.preset) {
			names = append(names, t.Name)
		}
		return strings.Join(names, " · ")
	}
	return ""
}

func (m *model) viewDebug() []string {
	vals := m.infoValues()
	var out []string
	out = append(out, " "+gradText("SYSTEM", m.frame, true))
	for i, l := range infoLabels {
		out = append(out, "  "+sDim.Render(fmt.Sprintf("%-9s", l))+sText.Render(ansi.Truncate(vals[i], m.w-14, "…")))
	}
	out = append(out, "  "+sDim.Render(fmt.Sprintf("%-9s", "Desktop"))+sText.Render(orUnknown(m.sys.Desktop)),
		"  "+sDim.Render(fmt.Sprintf("%-9s", "Config"))+sText.Render(configDir()),
		"  "+sDim.Render(fmt.Sprintf("%-9s", "Tweaks"))+sText.Render(fmt.Sprintf("%d applied by this tool", len(m.state))),
		"", " "+gradText("LOG", m.frame, true)+sFaint.Render("  every command and its output"))
	room := m.listH() - len(out)
	m.logOff = max(0, min(m.logOff, len(m.log)-room))
	end := len(m.log) - m.logOff
	for _, l := range m.log[max(0, end-room):max(0, end)] {
		st := sDim
		switch {
		case strings.Contains(l, "✓"):
			st = sGreen
		case strings.Contains(l, "✗"):
			st = sRed
		case strings.Contains(l, "▶"):
			st = sCyan
		}
		out = append(out, "  "+st.Render(ansi.Truncate(l, m.w-4, "…")))
	}
	return out
}

func (m *model) viewJobs() []string {
	f := m.frame
	ok, failed, doneN := 0, 0, 0
	sum := 0.0
	for _, j := range m.jobs {
		switch j.State {
		case jobOK:
			ok++
			doneN++
			sum += 1
		case jobFailed:
			failed++
			doneN++
			sum += 1
		case jobRunning:
			sum += max(0, j.Pct) / 100
		}
	}
	var out []string
	title := fmt.Sprintf("  WORKING  %d/%d", doneN, len(m.jobs))
	if m.done {
		sparkle := []string{"✦", "✧", "⋆", "·"}
		s := ""
		for i := 0; i < 5; i++ {
			s += lipgloss.NewStyle().Foreground(grad(i*9, f)).Render(sparkle[(f/4+i)%len(sparkle)]) + " "
		}
		title = fmt.Sprintf("  ALL DONE  %d ok", ok)
		if failed > 0 {
			title += fmt.Sprintf(" · %d failed (see Debug tab)", failed)
		}
		out = append(out, s+gradText(title, f, true))
	} else {
		out = append(out, gradText(title, f, true))
	}
	out = append(out, "  "+bar(m.w-12, sum/float64(max(1, len(m.jobs))), f)+sText.Render(fmt.Sprintf(" %3.0f%%", sum/float64(max(1, len(m.jobs)))*100)), "")

	// keep the running job in view; each job takes two lines
	per := 2
	room := (m.listH() + 1 - len(out)) / per
	first := 0
	for i, j := range m.jobs {
		if j.State == jobRunning {
			first = max(0, i-room/2)
		}
	}
	first = max(0, min(first, len(m.jobs)-room))
	for i := first; i < min(len(m.jobs), first+room); i++ {
		j := m.jobs[i]
		var icon, right string
		bw := 24
		switch j.State {
		case jobQueued:
			icon, right = sFaint.Render("·"), sFaint.Render(strings.Repeat("─", bw))+sFaint.Render(" queued")
		case jobRunning:
			icon = sCyan.Render(spinner[f%len(spinner)])
			pct := "  ..."
			if j.Pct >= 0 {
				pct = fmt.Sprintf(" %3.0f%%", j.Pct)
			}
			right = bar(bw, j.Pct/100, f+i*7) + sText.Render(pct) + sDim.Render(fmt.Sprintf(" %ds", int(time.Since(j.Started).Seconds())))
			if j.Pct < 0 {
				right = bar(bw, -1, f+i*7) + sText.Render("  ...") + sDim.Render(fmt.Sprintf(" %ds", int(time.Since(j.Started).Seconds())))
			}
		case jobOK:
			icon, right = sGreen.Render("✓"), sGreen.Render(strings.Repeat("━", bw))+sGreen.Render(fmt.Sprintf(" done %s", j.Took.Round(time.Second)))
		case jobFailed:
			icon, right = sRed.Render("✗"), sRed.Render(strings.Repeat("━", bw))+sRed.Render(" failed")
		}
		jn := j.Name
		if j.Via != "" {
			jn += " · via " + j.Via
		}
		name := sText.Render(ansi.Truncate(jn, m.w-50, "…"))
		if j.State == jobRunning {
			name = gradText(ansi.Truncate(jn, m.w-50, "…"), f, true)
		}
		out = append(out, pad("  "+icon+"  "+name, m.w-lipgloss.Width(right)-2)+right)
		last := j.Last
		if j.State == jobQueued {
			last = ""
		}
		st := sFaint
		if j.State == jobFailed {
			st = sRed
		}
		out = append(out, "     "+st.Render(ansi.Truncate(last, m.w-8, "…")))
	}
	return out
}

func (m *model) box(title string, body []string, w int) string {
	content := gradText(title, m.frame, true) + "\n\n" + strings.Join(body, "\n")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(grad(0, m.frame)).
		Padding(1, 2).Width(w).Render(content)
}

func (m *model) viewConfirm() string {
	w := min(m.w-4, 72)
	var body []string
	show := m.pending
	if len(show) > 12 {
		show = show[:12]
	}
	for _, j := range show {
		mark := sCyan.Render("▸ ")
		if j.Kind == "revert" {
			mark = sYellow.Render("↶ ")
		}
		body = append(body, mark+sText.Render(ansi.Truncate(j.Name, w-10, "…")))
	}
	if n := len(m.pending) - len(show); n > 0 {
		body = append(body, sDim.Render(fmt.Sprintf("  … and %d more", n)))
	}
	body = append(body, "")
	root := false
	for _, j := range m.pending {
		root = root || j.Root
	}
	switch {
	case dryRun:
		body = append(body, sYellow.Render("dry run: nothing will really change"))
	case runtime.GOOS == "windows" && !m.sys.Admin:
		body = append(body, sYellow.Render("⚠ not running as admin: system tweaks will fail"))
	case runtime.GOOS == "windows" && m.sys.PM == "":
		body = append(body, sRed.Render("⚠ winget is missing, app installs will fail"))
	case m.sys.FreeGB > 0 && m.sys.FreeGB < 3:
		body = append(body, sRed.Render(fmt.Sprintf("⚠ only %.1f GB free on the system disk: installs will probably fail", m.sys.FreeGB)))
	case risky(m.pending):
		body = append(body, sRed.Render("⚠ EXPERIMENTAL: can break things or lower security. Make a backup first."))
	case root && !m.sys.Admin:
		body = append(body, sDim.Render("you'll be asked for your sudo password first"))
	}
	ok := lipgloss.NewStyle().Background(grad(0, m.frame)).Foreground(lipgloss.Color("#0B0B12")).Bold(true).Render("  Enter  GO  ")
	no := lipgloss.NewStyle().Background(cFaint).Foreground(cText).Render("  Esc  cancel  ")
	body = append(body, "", ok+"   "+no)
	b := m.box(fmt.Sprintf("RUN %d JOB(S)?", len(m.pending)), body, w)

	// work out where the buttons landed so they can be clicked
	bw, bh := lipgloss.Width(b), lipgloss.Height(b)
	x0, y0 := (m.w-bw)/2, (m.h-bh)/2
	y := y0 + bh - 3 // last body line: border + padding below it
	m.okBtn = [3]int{x0 + 3, x0 + 3 + lipgloss.Width(ok), y}
	m.cancelBtn = [3]int{m.okBtn[1] + 3, m.okBtn[1] + 3 + lipgloss.Width(no), y}
	return b
}

func risky(js []Job) bool {
	for _, j := range js {
		if j.Risky {
			return true
		}
	}
	return false
}

func (m *model) viewHelp() string {
	keys := [][2]string{
		{"↑ ↓  j k  wheel", "move"},
		{"Space  x  click", "tick / untick (on a group: whole group)"},
		{"Enter", "install / apply / run what's ticked (or the row under the cursor)"},
		{"← →  h l", "fold / unfold a group"},
		{"Tab  Shift+Tab  1-5", "switch tabs (or click them)"},
		{"/", "search, Esc clears"},
		{"a  n", "tick all / none"},
		{"u", "update everything"},
		{"r", "rescan installed apps"},
		{"d", "debug tab"},
		{"PgUp PgDn  g G", "jump"},
		{"q  Ctrl+C", "quit"},
	}
	var body []string
	for _, k := range keys {
		body = append(body, sCyan.Render(fmt.Sprintf("%-22s", k[0]))+sText.Render(k[1]))
	}
	body = append(body, "", sDim.Render("Tweaks show ON/OFF. Ticking an ON tweak undoes it."),
		sDim.Render("Installed apps get updated to the latest version."), "", sFaint.Render("any key closes"))
	return m.box("KEYBINDS", body, min(m.w-4, 80))
}
