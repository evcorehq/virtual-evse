// SPDX-License-Identifier: MIT

package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// Field is a field of the form that starts a fleet.
type Field struct {
	Label string
	// Hint says what the field takes.
	Hint string
	// Value is the text at the start.
	Value string
}

// form asks for the plan of a fleet.
type form struct {
	*huh.Form

	fields []Field
	// values belong to the inputs, in the order of the fields.
	values []string
	// problem says what is wrong with the values.
	problem string
}

func newForm(fields []Field, colors *theme) *form {
	made := &form{
		Form: nil, fields: fields,
		values: make([]string, len(fields)), problem: "",
	}
	inputs := make([]huh.Field, len(fields))

	for index, field := range fields {
		made.values[index] = field.Value
		inputs[index] = huh.NewInput().Key(field.Label).Title(field.Label).
			Prompt("").Inline(true).Value(&made.values[index])
	}

	made.Form = huh.NewForm(huh.NewGroup(inputs...)).
		WithShowHelp(false).WithShowErrors(false).
		WithWidth(windowWidth - frameWidth).WithHeight(len(fields)).
		WithTheme(huh.ThemeFunc(func(bool) *huh.Styles {
			return formStyles(colors)
		}))

	return made
}

// formStyles puts the fields below each other, with a mark before the one
// that has the focus.
func formStyles(colors *theme) *huh.Styles {
	const labelWidth = 12

	styles := huh.ThemeBase(true)
	styles.FieldSeparator = lipgloss.NewStyle().SetString("\n")

	base := lipgloss.NewStyle().PaddingLeft(1).
		BorderForeground(colors.accent)

	for fields, mark := range map[*huh.FieldStyles]string{
		&styles.Focused: "▸", &styles.Blurred: space,
	} {
		side := lipgloss.NormalBorder()
		side.Left = mark
		fields.Base = base.
			Border(side, false, false, false, true)
		fields.Title = colors.plain.Width(labelWidth)
		fields.TextInput.Text = colors.plain
		fields.TextInput.Cursor = colors.plain
	}

	styles.Focused.Title = colors.strong.Width(labelWidth)

	return styles
}

// pressForm takes a key of the form: enter starts the fleet.
func (m *Model) pressForm(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == escape:
		m.form = nil

		return nil
	case msg.String() == enter:
		return m.submit()
	case msg.String() == "tab", msg.Code == tea.KeyDown:
		return m.form.next()
	case msg.String() == "shift+tab", msg.Code == tea.KeyUp:
		return m.form.before()
	default:
		return m.form.pass(msg)
	}
}

// submit starts the fleet, or shows what is wrong.
func (m *Model) submit() tea.Cmd {
	plan, err := m.cfg.Plan(m.form.values)
	if err != nil {
		m.form.problem = reason(err)

		return nil
	}

	// The next form starts with these values.
	for index, value := range m.form.values {
		m.cfg.Fields[index].Value = value
	}

	m.form = nil

	return m.start(plan)
}

// at returns the place of the field that has the focus.
func (f *form) at() int {
	focused := f.GetFocusedField().GetKey()

	return slices.IndexFunc(f.fields, func(one Field) bool {
		return one.Label == focused
	})
}

// next moves the focus down. The last field keeps it.
func (f *form) next() tea.Cmd {
	if f.at() == len(f.fields)-1 {
		return nil
	}

	return f.NextField()
}

// before moves the focus up. The first field keeps it.
func (f *form) before() tea.Cmd {
	if f.at() == none {
		return nil
	}

	return f.PrevField()
}

// pass gives a message to the form.
func (f *form) pass(msg tea.Msg) tea.Cmd {
	_, cmd := f.Update(msg) // the form changes in place

	return cmd
}

// panel draws the form, with the hint of the field below the fields.
func (f *form) panel(colors *theme) panel {
	problem := ""
	if f.problem != "" {
		problem = paint(colors.bad, "✕ "+f.problem)
	}

	lines := strings.Split(strings.TrimRight(f.View(), "\n"), "\n")

	return panel{
		title: "New fleet", note: "enter starts, esc closes",
		border: colors.accent,
		lines: append(lines, "",
			colors.faint.Render(f.fields[f.at()].Hint), problem),
	}
}
