// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"google.golang.org/grpc"
)

func newTUI(opts *options) *cobra.Command {
	var (
		plan  planFlags
		cards []string
	)

	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Show and drive the stations of a server in the terminal",
		Long: "tui shows the stations of vevse serve, single ones and a " +
			"fleet. It does what the other commands do. Press ? for the " +
			"keys, and A for the list of what can happen at a charger. The " +
			"flags fill the form that starts a fleet. The " +
			"stations go on after you quit, but a script that you run on " +
			"one of them ends.",
		Args: cobra.NoArgs,
	}
	plan.all(cmd, noEnd)

	// The form of a fleet has the flags of the plan only.
	form := pflag.NewFlagSet("", pflag.ContinueOnError)
	form.AddFlagSet(cmd.LocalNonPersistentFlags())

	cmd.Flags().StringArrayVar(&cards, "card", []string{"unknown=DEADBEEF"},
		"card for the list of actions, as NAME=ID, such as "+
			"expired=04A1B2C3; you can repeat it")

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		named, err := readCards(cards)
		if err != nil {
			return err
		}

		conn, closeConn, err := opts.connect(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		cfg := tuiConfig(conn, opts.address(), form, &plan)
		cfg.Named = named

		return showTUI(cmd.Context(), cfg)
	}

	return cmd
}

// readCards reads the --card flags. The ID can have its type after a space.
func readCards(flags []string) ([]tui.NamedCard, error) {
	var named []tui.NamedCard

	for _, flag := range flags {
		name, card, _ := strings.Cut(flag, "=")

		_, err := script.ParseStep(string(script.Token) + " " + card)
		if err != nil || name == "" || strings.TrimSpace(card) == "" {
			return nil, fmt.Errorf("%w: --card %q is not NAME=ID", errUsage,
				flag)
		}

		named = append(named, tui.NamedCard{Name: name, Card: card})
	}

	return named, nil
}

// tuiConfig makes the forms from the flags of the commands, so the terminal
// interface and the commands use the same words and defaults.
func tuiConfig(
	conn grpc.ClientConnInterface,
	address string,
	flags *pflag.FlagSet,
	plan *planFlags,
) tui.Config {
	return tui.Config{
		Fleets:   vevseapi.NewFleetServiceClient(conn),
		Stations: vevseapi.NewStationServiceClient(conn),
		Server:   address,
		Version:  version(),
		Fleet: planForm(&planFields{
			plan: plan, flags: flags, loaded: plan.config,
			add: func(plan *planFlags, cmd *cobra.Command) {
				plan.all(cmd, noEnd)
			},
		}, (*planFlags).request),
		Station: stationForm(),
		Script:  scriptForm(),
		Cards: planForm(newPlanFields((*planFlags).listFlags),
			func(plan *planFlags) ([]string, error) {
				_, text, err := plan.list()

				return text, err
			}),
		CA:      caForm(),
		Status:  statusText,
		Summary: lastText,
		Named:   nil,
	}
}

// fieldsOf returns a field for each flag.
func fieldsOf(flags *pflag.FlagSet) []tui.Field {
	var fields []tui.Field

	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Name != "help" {
			fields = append(fields, tui.Field{
				Label: flag.Name, Hint: flag.Usage,
				Value: flag.Value.String(), Choices: choicesOf(flag),
			})
		}
	})

	return fields
}

// choicesOf returns the values that a flag can have, or none for a text.
func choicesOf(flag *pflag.Flag) []tui.Choice {
	choice, isChoice := flag.Value.(interface{ Choices() []tui.Choice })
	if !isChoice {
		return nil
	}

	return choice.Choices()
}

// setFlags gives the flags the values of their fields.
func setFlags(flags *pflag.FlagSet, values []string) error {
	fields := fieldsOf(flags)

	for index, value := range values {
		err := flags.Set(fields[index].Label, value)
		if err != nil {
			return fmt.Errorf("%w: %w", errUsage, err)
		}
	}

	return nil
}

// flagForm returns a form with a field for each flag.
func flagForm[Result any](
	flags *pflag.FlagSet, read func() (Result, error),
) tui.Form[Result] {
	return tui.Form[Result]{
		Fields: fieldsOf(flags),
		Read: func(values []string) (Result, error) {
			err := setFlags(flags, values)
			if err != nil {
				var none Result

				return none, err
			}

			return read()
		},
		Refill: nil,
	}
}

func stationForm() tui.Form[*vevseapi.StartStationRequest] {
	var station stationFlags

	cmd := &cobra.Command{}
	station.flags(cmd)

	return flagForm(cmd.Flags(), station.request)
}

func caForm() tui.Form[[]string] {
	var authority caFlags

	cmd := &cobra.Command{}
	authority.flags(cmd)

	return flagForm(cmd.Flags(), func() ([]string, error) {
		files, err := authority.create()
		if err != nil {
			return nil, err
		}

		return files.lines(), nil
	})
}

func scriptForm() tui.Form[tui.Run] {
	var (
		flags runFlags
		path  string
	)

	cmd := &cobra.Command{}
	flags.flags(cmd)
	cmd.Flags().StringVar(&path, "file", "",
		"script, one action per line, such as examples/session.txt")

	return flagForm(cmd.Flags(), func() (tui.Run, error) {
		steps, err := readScript(path)
		if err != nil {
			return tui.Run{}, err
		}

		return tui.Run{
			Name: filepath.Base(path), Steps: steps, EVSE: int(flags.evse),
			Card: flags.card, Speed: flags.speed,
		}, nil
	})
}

// planFields are the flags of a plan. A config file can fill them.
type planFields struct {
	plan  *planFlags
	flags *pflag.FlagSet
	// loaded is the config file that filled the flags.
	loaded string
	add    func(*planFlags, *cobra.Command)
}

func newPlanFields(add func(*planFlags, *cobra.Command)) *planFields {
	made := &planFields{plan: nil, flags: nil, loaded: "", add: add}
	_ = made.load("") // without a file there is nothing to fail

	return made
}

// load starts again from the defaults, and takes the options of a file.
func (p *planFields) load(path string) error {
	plan, cmd := new(planFlags), &cobra.Command{}
	p.add(plan, cmd)

	plan.config = path

	err := plan.loadConfig(cmd, nil)
	if err != nil {
		return err
	}

	p.plan, p.flags, p.loaded = plan, cmd.Flags(), path

	return nil
}

// planForm returns the form of a plan. A new config file fills the fields
// first, so that the user sees what it says.
func planForm[Result any](
	fields *planFields, read func(*planFlags) (Result, error),
) tui.Form[Result] {
	return tui.Form[Result]{
		Fields: fieldsOf(fields.flags),
		Read: func(values []string) (Result, error) {
			err := setFlags(fields.flags, values)
			if err != nil {
				var none Result

				return none, err
			}

			return read(fields.plan)
		},
		Refill: func(values []string) ([]tui.Field, error) {
			place := slices.IndexFunc(fieldsOf(fields.flags),
				func(one tui.Field) bool { return one.Label == flagConfig })

			if values[place] == fields.loaded {
				return nil, nil
			}

			err := fields.load(values[place])
			if err != nil {
				return nil, err
			}

			return fieldsOf(fields.flags), nil
		},
	}
}

// showTUI shows the terminal interface until the user quits or ctx ends.
// Tests pass options that replace the terminal.
func showTUI(
	ctx context.Context,
	cfg tui.Config,
	options ...tea.ProgramOption,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	program := tea.NewProgram(tui.NewModel(ctx, cfg), options...)

	// The program restores the terminal before it ends.
	go func() {
		<-ctx.Done()
		program.Quit()
	}()

	_, err := program.Run()
	if err != nil {
		return fmt.Errorf("%w: terminal: %w", errFailed, err)
	}

	return nil
}
