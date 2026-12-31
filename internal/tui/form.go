// SPDX-License-Identifier: MIT

package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// Field is a field of a form.
type Field struct {
	Label string
	// Hint says what the field takes.
	Hint string
	// Value is the text at the start.
	Value string
	// Choices are the only values it can have. Without them it is a text.
	Choices []Choice
}

// Choice is a value of a field that the user selects.
type Choice struct {
	Value string
	// About says what it stands for. The form shows it in place of the hint.
	About string
}

// Form is a form that asks for what a command needs.
type Form[Result any] struct {
	Fields []Field
	// Read makes the result from the values of the fields, in their order.
	Read func(values []string) (Result, error)
	// Refill returns other fields when the values name a file that fills
	// them, or nil to go on with Read. A form can have no Refill.
	Refill func(values []string) ([]Field, error)
}

// form is an open form.
type form struct {
	*huh.Form

	title, note string
	fields      []Field
	// values belong to the inputs, in the order of the fields.
	values []string
	// news says what is wrong with the values, or what filled them.
	news   string
	failed bool
	// send does what the form is for.
	send func() (tea.Cmd, error)
}

// openForm opens a form. Then run does something with its result.
func openForm[Result any](
	model *Model, title, note string, spec *Form[Result],
	run func(Result) tea.Cmd,
) tea.Cmd {
	opened := newForm(title, note, spec.Fields, &model.colors)
	opened.send = func() (tea.Cmd, error) {
		isNew, err := spec.refill(opened.values)
		if err != nil {
			return nil, err
		}

		if isNew {
			again := openForm(model, title, note, spec, run)
			model.form.news = "The file filled the form. Check it, then " +
				"press enter."

			return again, nil
		}

		result, err := spec.read(opened.values)
		if err != nil {
			return nil, err
		}

		model.form = nil

		return run(result), nil
	}
	model.form = opened

	return opened.Init()
}

// refill takes the fields of a file that the values name, and tells whether
// there were any.
func (f *Form[Result]) refill(values []string) (bool, error) {
	if f.Refill == nil {
		return false, nil
	}

	fields, err := f.Refill(values)
	if fields == nil || err != nil {
		return false, err
	}

	f.Fields = fields

	return true, nil
}

// read makes the result. The next form starts with these values.
//
//nolint:ireturn // each form has its own result
func (f *Form[Result]) read(values []string) (Result, error) {
	result, err := f.Read(values)
	if err != nil {
		return result, err
	}

	for index, value := range values {
		f.Fields[index].Value = value
	}

	return result, nil
}

func newForm(title, note string, fields []Field, colors *theme) *form {
	made := &form{
		Form: nil, title: title, note: note, fields: fields,
		values: make([]string, len(fields)), news: "", failed: false,
		send: nil,
	}
	inputs := make([]huh.Field, len(fields))

	for index, field := range fields {
		made.values[index] = field.Value
		inputs[index] = field.input(&made.values[index],
			labelWidth(fields))
	}

	made.Form = huh.NewForm(huh.NewGroup(inputs...)).
		WithShowHelp(false).WithShowErrors(false).
		WithWidth(windowWidth - frameWidth).WithHeight(len(fields)).
		WithTheme(huh.ThemeFunc(func(bool) *huh.Styles {
			return formStyles(colors, labelWidth(fields))
		}))

	return made
}

// input returns what the user types into, or a list to select from.
//
//nolint:ireturn // the form takes the interface
func (f Field) input(value *string, width int) huh.Field {
	if len(f.Choices) == none {
		return huh.NewInput().Key(f.Label).Title(f.Label).
			Prompt("").Inline(true).Value(value)
	}

	// The list has its title on a line of its own, so the label is a part of
	// each option.
	label := lipgloss.NewStyle().Width(width).Render(f.Label)
	options := make([]huh.Option[string], len(f.Choices))

	for index, choice := range f.Choices {
		options[index] = huh.NewOption(
			label+"‹ "+cmp.Or(choice.Value, "none")+" ›", choice.Value)
	}

	return huh.NewSelect[string]().Key(f.Label).Options(options...).
		Inline(true).Value(value)
}

// hint says what the field takes, or what its choice stands for.
func (f Field) hint(value string) string {
	for _, choice := range f.Choices {
		if choice.Value == value {
			return "← → " + choice.About
		}
	}

	return f.Hint
}

// labelWidth returns a width that has room for the longest label and a space.
func labelWidth(fields []Field) int {
	const (
		gap   = 1
		least = 11
	)

	width := least

	for _, field := range fields {
		width = max(width, lipgloss.Width(field.Label))
	}

	return width + gap
}

// formStyles puts the fields below each other, with a mark before the one
// that has the focus.
func formStyles(colors *theme, width int) *huh.Styles {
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
		fields.Title = colors.plain.Width(width)
		fields.SelectedOption = colors.plain
		fields.PrevIndicator = lipgloss.NewStyle()
		fields.NextIndicator = lipgloss.NewStyle()
		fields.TextInput.Text = colors.plain
		fields.TextInput.Cursor = colors.plain
	}

	styles.Focused.Title = colors.strong.Width(width)
	styles.Focused.SelectedOption = colors.strong

	return styles
}

// pressForm takes a key of the form: enter sends it.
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
	case m.form.ignores(msg):
		return nil
	default:
		return m.form.pass(msg)
	}
}

// ignores says whether a key is nothing for the field with the focus: a list of
// choices takes the arrows only.
func (f *form) ignores(msg tea.KeyPressMsg) bool {
	return len(f.fields[f.at()].Choices) != none &&
		msg.Code != tea.KeyLeft && msg.Code != tea.KeyRight
}

// submit does what the form is for, or shows what is wrong.
func (m *Model) submit() tea.Cmd {
	opened := m.form

	cmd, err := opened.send()
	if err != nil {
		opened.news, opened.failed = reason(err), true
	}

	return cmd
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
	news := colors.plain.Render(f.news)
	if f.failed {
		news = paint(colors.bad, "✕ "+f.news)
	}

	lines := strings.Split(strings.TrimRight(f.View(), "\n"), "\n")

	return panel{
		title: f.title, note: f.note,
		border: colors.accent,
		lines: append(lines, "",
			colors.faint.Render(f.fields[f.at()].hint(f.values[f.at()])), news),
	}
}
