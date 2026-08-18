package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	internal "dango/internal"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/pelletier/go-toml"
)

// ============================================================
// theme
// ============================================================

const (
	colorPink   = lipgloss.Color("212") // stick / "adding" mood
	colorOrange = lipgloss.Color("209") // stuck / "removing" mood
	colorGreen  = lipgloss.Color("114") // confirmed / selected-to-add
	colorRed    = lipgloss.Color("203") // marked-to-remove
	colorMuted  = lipgloss.Color("243") // already-stuck / dimmed
	colorText   = lipgloss.Color("252")
	colorDark   = lipgloss.Color("235")
)

var (
	cursorGlyph = "> "

	plainStyle  = lipgloss.NewStyle().Foreground(colorText)
	mutedStyle  = lipgloss.NewStyle().Foreground(colorMuted)
	addedStyle  = lipgloss.NewStyle().Foreground(colorGreen)
	removeStyle = lipgloss.NewStyle().Foreground(colorRed)

	footerHintStyle  = lipgloss.NewStyle().Foreground(colorMuted)
	footerCountStyle = lipgloss.NewStyle().Bold(true)
)

// appFrame builds the bordered container + colored header + footer used by
// both pickers, keyed to an accent color so stick/stuck feel distinct.
func appFrame(accent lipgloss.Color) (border, header, footer lipgloss.Style, cursor lipgloss.Style) {
	border = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(1, 2)

	header = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorDark).
		Background(accent).
		Padding(0, 2).
		MarginBottom(1)

	footer = lipgloss.NewStyle().
		Foreground(colorMuted).
		MarginTop(1)

	cursor = lipgloss.NewStyle().Foreground(accent).Bold(true)
	return
}

func countTrue(m map[string]bool) int {
	n := 0
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

// copyToClipboard shells out to the platform clipboard utility directly,
// with stdout/stderr explicitly discarded so nothing can leak past the
// running TUI (unlike internal.CopyToClipboard, which was echoing output).
func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		switch {
		case commandExists("wl-copy"):
			cmd = exec.Command("wl-copy")
		case commandExists("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard")
		case commandExists("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--input")
		default:
			return fmt.Errorf("no clipboard utility found (install xclip, xsel, or wl-clipboard)")
		}
	case "windows":
		cmd = exec.Command("clip")
	default:
		return fmt.Errorf("unsupported platform for clipboard: %s", runtime.GOOS)
	}
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// styleList applies the shared list chrome (pagination dots, filter prompt,
// empty state) tinted to the given accent color, and turns off the list's
// own title/help/status bar since we render those ourselves.
func styleList(l *list.Model, accent lipgloss.Color) {
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.Styles.ActivePaginationDot = lipgloss.NewStyle().Foreground(accent).SetString("●")
	l.Styles.InactivePaginationDot = lipgloss.NewStyle().Foreground(colorMuted).SetString("●")
	l.Styles.NoItems = mutedStyle
	l.FilterInput.PromptStyle = lipgloss.NewStyle().Foreground(accent)
	l.FilterInput.Cursor.Style = lipgloss.NewStyle().Foreground(accent)
}

func main() {
	ensureDBExists()
	if len(os.Args) < 2 {
		fmt.Println("Usage: dango <command>")
		return
	}
	command := os.Args[1]
	switch command {
	case "stick":
		if err := runStick(); err != nil {
			fmt.Fprintf(os.Stderr, "dango stick: %v\n", err)
			os.Exit(1)
		}
	case "stuck":
		if err := runStuck(); err != nil {
			fmt.Fprintf(os.Stderr, "dango stuck: %v\n", err)
			os.Exit(1)
		}
	case "drop":
		internal.RemoveAllItems()
	case "serve":
		internal.OutputSelectedItems()
	case "box":
		// prompt user to create new toml
		// list dangos to edit
		//
	default:
		//TODO add option for multiple dangos and make this i select of dangos
		// alt command will be box
		fmt.Println("🍡 No command provided <stick |stuck | serve | drop>")
	}
}

// ============================================================
// stick: pick candidates to ADD, via bubbles/list search + multi-select
// ============================================================

type stickItem struct {
	value string
}

func (i stickItem) Title() string       { return i.value }
func (i stickItem) Description() string { return "" }
func (i stickItem) FilterValue() string { return i.value }

// stickDelegate renders each row: 🍡 = selected this session, 🍙 = already
// in the DB before the picker opened, ✨ = neither.
type stickDelegate struct {
	selected map[string]bool
	picked   map[string]bool
	cursor   lipgloss.Style
}

func (d stickDelegate) Height() int                             { return 1 }
func (d stickDelegate) Spacing() int                             { return 0 }
func (d stickDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd { return nil }

func (d stickDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	it, ok := listItem.(stickItem)
	if !ok {
		return
	}

	checkbox := "[ ]"
	state := plainStyle
	switch {
	case d.selected[it.value]:
		checkbox = "[x]"
		state = addedStyle
	case d.picked[it.value]:
		checkbox = "[o]"
		state = mutedStyle
	}

	row := fmt.Sprintf("%s %s", checkbox, it.value)
	if index == m.Index() {
		fmt.Fprint(w, d.cursor.Render(cursorGlyph)+state.Bold(true).Render(row))
	} else {
		fmt.Fprint(w, "  "+state.Render(row))
	}
}

type stickModel struct {
	list     list.Model
	selected map[string]bool
	picked   map[string]bool
	border   lipgloss.Style
	header   lipgloss.Style
	footer   lipgloss.Style
}

func (m stickModel) Init() tea.Cmd { return nil }

func (m stickModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		fw, fh := m.border.GetFrameSize()
		const chromeLines = 4 // header (1 line + margin) + footer (1 line + margin)
		m.list.SetSize(msg.Width-fw, msg.Height-fh-chromeLines)
		return m, nil

	case tea.KeyMsg:
		if m.list.FilterState() != list.Filtering {
			switch msg.String() {
			case "ctrl+c":
				m.selected = map[string]bool{} // force-quit: add nothing
				return m, tea.Quit
			case "q", "enter":
				return m, tea.Quit
			case " ":
				if it, ok := m.list.SelectedItem().(stickItem); ok {
					m.selected[it.value] = !m.selected[it.value]
				}
				return m, nil
			case "ctrl+a":
				for _, li := range m.list.Items() {
					if it, ok := li.(stickItem); ok {
						m.selected[it.value] = true
					}
				}
				return m, nil
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m stickModel) View() string {
	width := m.list.Width()
	header := m.header.Width(width).Render("dango stick")
	count := footerCountStyle.Render(fmt.Sprintf("%d selected", countTrue(m.selected)))
	hints := footerHintStyle.Render("  ·  space toggle  ·  ctrl+a all  ·  / search  ·  enter/q confirm  ·  ctrl+c cancel")
	footer := m.footer.Width(width).Render(count + hints)

	return m.border.Render(lipgloss.JoinVertical(lipgloss.Left, header, m.list.View(), footer))
}

// runStick gathers candidate items (piped in, e.g.
// `find . | grep foo | dango stick`, or from internal.ReadInput() when
// nothing is piped) and opens a searchable multi-select picker. Selected
// items are added to the DB; nothing already stuck is touched.
func runStick() error {
	items, err := gatherStickInput()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Println("No items to pick from.")
		return nil
	}

	picked := make(map[string]bool, len(items))
	listItems := make([]list.Item, 0, len(items))
	for _, it := range items {
		if internal.FindInDB(it) != "" {
			picked[it] = true
		}
		listItems = append(listItems, stickItem{value: it})
	}

	border, header, footer, cursor := appFrame(colorPink)
	delegate := stickDelegate{selected: make(map[string]bool), picked: picked, cursor: cursor}

	l := list.New(listItems, delegate, 0, 0)
	styleList(&l, colorPink)
	l.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "toggle")),
			key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "select all")),
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "confirm")),
		}
	}

	m := stickModel{
		list:     l,
		selected: delegate.selected,
		picked:   picked,
		border:   border,
		header:   header,
		footer:   footer,
	}

	finalModel, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("running picker: %w", err)
	}
	fm, ok := finalModel.(stickModel)
	if !ok {
		return fmt.Errorf("unexpected model type returned from picker")
	}

	added := 0
	for value, isSelected := range fm.selected {
		if isSelected && !picked[value] {
			internal.AddToDB(value)
			added++
		}
	}
	fmt.Printf("%d picked up.\n", added)
	return nil
}

// gatherStickInput reads candidate items from stdin if something has been
// piped in (e.g. via grep), otherwise falls back to internal.ReadInput().
func gatherStickInput() ([]string, error) {
	stat, err := os.Stdin.Stat()
	if err == nil && (stat.Mode()&os.ModeCharDevice) == 0 && stat.Size() != 0 {
		var lines []string
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				lines = append(lines, line)
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("reading piped input: %w", err)
		}
		return lines, nil
	}
	return internal.ReadInput(), nil
}

// ============================================================
// stuck: browse what's currently stuck, mark items to REMOVE
// ============================================================

type stuckItem struct {
	value string
}

func (i stuckItem) Title() string       { return i.value }
func (i stuckItem) Description() string { return "" }
func (i stuckItem) FilterValue() string { return i.value }

// stuckDelegate renders each row: 🗑 = marked for removal, 🍡 = staying put.
type stuckDelegate struct {
	marked map[string]bool
	cursor lipgloss.Style
}

func (d stuckDelegate) Height() int                             { return 1 }
func (d stuckDelegate) Spacing() int                             { return 0 }
func (d stuckDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd { return nil }

func (d stuckDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	it, ok := listItem.(stuckItem)
	if !ok {
		return
	}

	checkbox := "[ ]"
	state := plainStyle
	if d.marked[it.value] {
		checkbox = "[x]"
		state = removeStyle
	}

	row := fmt.Sprintf("%s %s", checkbox, it.value)
	if index == m.Index() {
		fmt.Fprint(w, d.cursor.Render(cursorGlyph)+state.Bold(true).Render(row))
	} else {
		fmt.Fprint(w, "  "+state.Render(row))
	}
}

type stuckModel struct {
	list   list.Model
	marked map[string]bool
	copied string
	border lipgloss.Style
	header lipgloss.Style
	footer lipgloss.Style
}

func (m stuckModel) Init() tea.Cmd { return nil }

func (m stuckModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		fw, fh := m.border.GetFrameSize()
		const chromeLines = 4
		m.list.SetSize(msg.Width-fw, msg.Height-fh-chromeLines)
		return m, nil

	case tea.KeyMsg:
		if m.list.FilterState() != list.Filtering {
			switch msg.String() {
			case "ctrl+c":
				m.marked = map[string]bool{} // force-quit: remove nothing
				return m, tea.Quit
			case "q", "enter":
				return m, tea.Quit
			case " ":
				if it, ok := m.list.SelectedItem().(stuckItem); ok {
					m.marked[it.value] = !m.marked[it.value]
				}
				return m, nil
			case "ctrl+a":
				for _, li := range m.list.Items() {
					if it, ok := li.(stuckItem); ok {
						m.marked[it.value] = true
					}
				}
				return m, nil
			case "c":
				if it, ok := m.list.SelectedItem().(stuckItem); ok {
					if err := copyToClipboard(it.value); err != nil {
						m.copied = "copy failed: " + err.Error()
					} else {
						m.copied = "copied \"" + it.value + "\""
					}
				}
				return m, nil
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m stuckModel) View() string {
	width := m.list.Width()
	header := m.header.Width(width).Render("dango stuck")
	count := footerCountStyle.Render(fmt.Sprintf("%d marked", countTrue(m.marked)))
	hints := footerHintStyle.Render("  ·  space mark  ·  ctrl+a all  ·  c copy  ·  / search  ·  enter/q confirm  ·  ctrl+c cancel")
	line := count + hints
	if m.copied != "" {
		line = footerCountStyle.Render(m.copied) + footerHintStyle.Render("  ·  ") + line
	}
	footer := m.footer.Width(width).Render(line)

	return m.border.Render(lipgloss.JoinVertical(lipgloss.Left, header, m.list.View(), footer))
}

// runStuck opens a searchable browser over everything currently stuck.
// Space marks an item for removal, ctrl+a marks everything visible
// (respects an active filter), c copies the highlighted item, and enter
// confirms — anything marked gets removed from the DB. q/ctrl+c cancels
// without removing anything.
func runStuck() error {
	db := internal.ViewDB(internal.Path)
	if len(db.Items) == 0 {
		fmt.Println("Nothing stuck yet.")
		return nil
	}

	listItems := make([]list.Item, 0, len(db.Items))
	for _, it := range db.Items {
		listItems = append(listItems, stuckItem{value: it})
	}

	border, header, footer, cursor := appFrame(colorOrange)
	delegate := stuckDelegate{marked: make(map[string]bool), cursor: cursor}

	l := list.New(listItems, delegate, 0, 0)
	styleList(&l, colorOrange)
	l.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "mark for removal")),
			key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "mark all")),
			key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "copy")),
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "confirm removal")),
		}
	}

	m := stuckModel{
		list:   l,
		marked: delegate.marked,
		border: border,
		header: header,
		footer: footer,
	}

	finalModel, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("running browser: %w", err)
	}
	fm, ok := finalModel.(stuckModel)
	if !ok {
		return fmt.Errorf("unexpected model type returned from browser")
	}

	removed := 0
	for value, isMarked := range fm.marked {
		if isMarked {
			internal.RemoveFromDB(value)
			removed++
		}
	}
	fmt.Printf("%d dropped.\n", removed)
	return nil
}

// ============================================================
// shared setup
// ============================================================

func ensureDBExists() {
	if _, err := os.Stat(internal.Path); os.IsNotExist(err) {
		dir := filepath.Dir(internal.Path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating directory: %v\n", err)
			os.Exit(1)
		}
		emptyDB := internal.MyDB{Items: []string{}}
		data, err := toml.Marshal(emptyDB)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling empty DB: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(internal.Path, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating dango.toml: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Created new dango.toml file.")
	}
}
