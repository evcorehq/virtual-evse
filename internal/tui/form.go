// SPDX-License-Identifier: MIT

package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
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
	fields []Field
	inputs []textinput.Model
	at     int
	// problem says what is wrong with the values.
	problem string
}

func newForm(fields []Field) *form {
	inputs := make([]textinput.Model, len(fields))

	for index, field := range fields {
		inputs[index] = textinput.New()
		inputs[index].Prompt = ""
		inputs[index].SetValue(field.Value)
	}

	return &form{fields: fields, inputs: inputs, at: none, problem: ""}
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
		return m.form.focus(m.form.at + 1)
	case msg.String() == "shift+tab", msg.Code == tea.KeyUp:
		return m.form.focus(m.form.at - 1)
	default:
		return m.form.pass(msg)
	}
}

// submit starts the fleet, or shows what is wrong.
func (m *Model) submit() tea.Cmd {
	plan, err := m.cfg.Plan(m.form.values())
	if err != nil {
		m.form.problem = reason(err)

		return nil
	}

	// The next form starts with these values.
	for index, value := range m.form.values() {
		m.cfg.Fields[index].Value = value
	}

	m.form = nil

	return m.start(plan)
}

func (f *form) values() []string {
	values := make([]string, len(f.inputs))
	for index := range f.inputs {
		values[index] = f.inputs[index].Value()
	}

	return values
}

// focus moves the cursor to a field. The last one goes on to the first.
func (f *form) focus(index int) tea.Cmd {
	f.inputs[f.at].Blur()
	f.at = (index + len(f.inputs)) % len(f.inputs)

	return f.inputs[f.at].Focus()
}

// pass gives a message to the field with the cursor.
func (f *form) pass(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd

	f.inputs[f.at], cmd = f.inputs[f.at].Update(msg)

	return cmd
}

// panel draws the form, with the hint of the field below the fields.
func (f *form) panel(colors *theme) panel {
	const labelWidth = 12

	lines := make([]string, none, len(f.inputs))

	for index, field := range f.fields {
		marker, label := "  ", colors.plain
		if index == f.at {
			marker, label = colors.key.Render("▸ "), colors.strong
		}

		lines = append(lines, marker+
			label.Render(fit(field.Label, labelWidth))+f.inputs[index].View())
	}

	problem := ""
	if f.problem != "" {
		problem = paint(colors.bad, "✕ "+f.problem)
	}

	lines = append(lines, "", colors.faint.Render(f.fields[f.at].Hint),
		problem)

	return panel{
		title: "New fleet", note: "enter starts, esc closes",
		border: colors.accent, lines: lines,
	}
}

// helpPanel draws the window with the keys.
func (m *Model) helpPanel() panel {
	const keyWidth = 8

	line := func(binding key.Binding) string {
		told := binding.Help()

		return "  " + m.colors.key.Render(fit(told.Key, keyWidth)) +
			m.colors.plain.Render(told.Desc)
	}

	lines := []string{m.colors.strong.Render("On the station with the " +
		"cursor, or on the marked ones")}
	for _, one := range m.keys.acts {
		lines = append(lines, line(one.Binding))
	}

	lines = append(lines, line(m.keys.command)+", such as demand 10 1", "",
		m.colors.strong.Render("Fleet"))
	for _, one := range []key.Binding{
		m.keys.start, m.keys.stop, m.keys.faster, m.keys.slower,
		m.keys.mark, m.keys.markAll, m.keys.open, m.keys.quit,
	} {
		lines = append(lines, line(one))
	}

	return panel{
		title: "Keys", note: "any key closes", border: m.colors.accent,
		lines: append(lines, "",
			m.colors.faint.Render("The fleet goes on after you quit.")),
	}
}
