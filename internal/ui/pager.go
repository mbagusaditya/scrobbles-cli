package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// IsTTY reports whether stdout is connected to an interactive terminal.
func IsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// Page renders a scrollable TUI viewport with a sticky header and footer status bar.
// If stdout is not a TTY, or disabled is true, it prints header + body directly.
func Page(header, body, footerHint string, disabled bool) error {
	plain := func() {
		if header != "" {
			fmt.Println(header)
		}
		if body != "" {
			fmt.Println(body)
		}
		if footerHint != "" {
			fmt.Println()
			fmt.Println(footerHint)
		}
	}

	if disabled || !IsTTY() {
		plain()
		return nil
	}

	m := newPagerModel(header, body, footerHint)
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		// Fallback cleanly to plain output if alt-screen fails.
		plain()
		return nil
	}
	return nil
}

type pagerModel struct {
	header     string
	body       string
	footerHint string
	viewport   viewport.Model
	ready      bool
	bodyLines  int
}

func newPagerModel(header, body, footerHint string) pagerModel {
	lines := strings.Count(body, "\n") + 1
	if body == "" {
		lines = 0
	}
	return pagerModel{
		header:     header,
		body:       body,
		footerHint: footerHint,
		bodyLines:  lines,
	}
}

func (m pagerModel) Init() tea.Cmd {
	return nil
}

func (m pagerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "g", "home":
			m.viewport.GotoTop()
			return m, nil
		case "G", "end":
			m.viewport.GotoBottom()
			return m, nil
		}

	case tea.WindowSizeMsg:
		headerHeight := 0
		if m.header != "" {
			headerHeight = lipgloss.Height(m.header)
		}
		// Reserve 1 line for the status bar (plus 1 if footerHint exists).
		footerHeight := 1
		if m.footerHint != "" {
			footerHeight++
		}
		vpHeight := msg.Height - headerHeight - footerHeight
		if vpHeight < 1 {
			vpHeight = 1
		}

		if !m.ready {
			m.viewport = viewport.New(msg.Width, vpHeight)
			m.viewport.YPosition = headerHeight
			m.viewport.SetContent(m.body)
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = vpHeight
		}
	}

	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m pagerModel) View() string {
	if !m.ready {
		return Muted.Render("Loading...")
	}

	var b strings.Builder
	if m.header != "" {
		b.WriteString(m.header)
		b.WriteByte('\n')
	}

	b.WriteString(m.viewport.View())
	b.WriteByte('\n')

	if m.footerHint != "" {
		b.WriteString(m.footerHint)
		b.WriteByte('\n')
	}

	pct := int(m.viewport.ScrollPercent() * 100)
	controls := Muted.Render("↑/↓ j/k scroll · pgup/pgdn page · g/G top/end · q quit")
	status := Highlight.Render(fmt.Sprintf("%3d%%", pct))
	gap := max(m.viewport.Width-VisualWidth(controls)-VisualWidth(status), 1)
	b.WriteString(controls)
	b.WriteString(strings.Repeat(" ", gap))
	b.WriteString(status)

	return b.String()
}
