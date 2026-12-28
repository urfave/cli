package cli

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCategoriesOfCommands(t *testing.T) {
	// One "category: commands" string per category.
	visible := func(cmd *Command) []string {
		var got []string
		for _, category := range cmd.VisibleCategories() {
			var names []string
			for _, c := range category.VisibleCommands() {
				names = append(names, c.Name)
			}
			got = append(got, category.Name()+": "+strings.Join(names, " "))
		}
		return got
	}

	newCommands := func() []*Command {
		return []*Command{
			{Name: "push", Category: "remote"},
			{Name: "clone", Category: "Setup"},
			{Name: "gc", Category: "hidden", Hidden: true},
			{Name: "status"},
			{Name: "init", Category: "Setup"},
			{Name: "ls-remote", Category: "remote", Hidden: true},
			{Name: "merge", Category: "Branch"},
		}
	}

	t.Run("before Run", func(t *testing.T) {
		var cmd Command
		assert.Empty(t, cmd.VisibleCategories())

		cmd.Commands = newCommands()
		assert.Equal(t, []string{": status", "Branch: merge", "remote: push", "Setup: clone init"}, visible(&cmd))
	})

	t.Run("added after Run", func(t *testing.T) {
		cmd := &Command{HideHelp: true, Commands: []*Command{{Name: "push"}}, Action: noop}
		mustRun(t, cmd)
		cmd.Commands = append(cmd.Commands, &Command{Name: "pull"})
		assert.Equal(t, []string{": push pull"}, visible(cmd))
	})

	// Help can show a subcommand that does not run.
	for name, args := range map[string][]string{"subcommand does not run": nil, "subcommand runs": {"sub"}} {
		t.Run(name, func(t *testing.T) {
			sub := &Command{Name: "sub", Commands: newCommands(), Action: noop}
			root := &Command{Commands: append(newCommands(), sub), Action: noop}
			mustRun(t, root, args...)

			assert.Equal(t, []string{": status sub help", "Branch: merge", "remote: push", "Setup: clone init"}, visible(root))
			// The help of a subcommand leaves out the help command.
			assert.Equal(t, []string{": status", "Branch: merge", "remote: push", "Setup: clone init"}, visible(sub))
		})
	}

	t.Run("all hidden", func(t *testing.T) {
		cmd := &Command{HideHelp: true, Commands: []*Command{{Name: "gc", Hidden: true}}, Action: noop}
		mustRun(t, cmd)
		assert.Empty(t, cmd.VisibleCategories())
	})
}

type visibleStubFlag struct{ stubFlag }

func (*visibleStubFlag) IsVisible() bool { return true }

func TestCategoriesOfFlags(t *testing.T) {
	// One "category: flags" string per category.
	visible := func(cmd *Command) []string {
		var got []string
		for _, category := range cmd.VisibleFlagCategories() {
			var names []string
			for _, f := range category.Flags() {
				names = append(names, f.Names()[0])
			}
			got = append(got, category.Name()+": "+strings.Join(names, " "))
		}
		return got
	}

	t.Run("sorted, without the hidden flags", func(t *testing.T) {
		cmd := &Command{
			Flags: []Flag{
				&StringFlag{Name: "name"},
				&StringFlag{Name: "secret", Hidden: true},
				&IntFlag{Name: "port", Category: "net"},
				&StringFlag{Name: "host", Category: "net"},
				&BoolFlag{Name: "trace", Category: "debug", Hidden: true},
				&stubFlag{name: "uncategorizable"},
			},
			MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
				Category: "format",
				Flags:    [][]Flag{{&BoolFlag{Name: "json"}}},
			}},
			Action: noop,
		}
		mustRun(t, cmd)
		assert.Equal(t, []string{": help name", "format: json", "net: host port"}, visible(cmd))
	})

	t.Run("case-insensitive category and flag order", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{
			&StringFlag{Name: "aaa", Category: "Zebra"},
			&StringFlag{Name: "Zulu", Category: "apple"},
			&StringFlag{Name: "apple", Category: "apple"},
		}}
		assert.Equal(t, []string{"apple: apple Zulu", "Zebra: aaa"}, visible(cmd))
	})

	t.Run("flags sorted by name, also with a one-letter name", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{
			&StringFlag{Name: "zap", Category: "net"},
			&StringFlag{Name: "b", Aliases: []string{"bravo"}, Category: "net"},
			&StringFlag{Name: "apple", Category: "net"},
		}}
		assert.Equal(t, []string{"net: apple b zap"}, visible(cmd))
	})

	t.Run("visible flag without CategorizableFlag", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{
			&visibleStubFlag{stubFlag{name: "custom"}},
			&IntFlag{Name: "port", Category: "net"},
		}}
		out := mustRun(t, cmd, "--help")
		assert.Contains(t, out, "stub:custom")
		assert.Equal(t, []string{": custom help", "net: port"}, visible(cmd))
	})

	t.Run("no categories", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "name"}}, Action: noop}
		mustRun(t, cmd)
		assert.Empty(t, visible(cmd))
	})

	t.Run("before Run", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "host", Category: "net"}}}
		assert.Equal(t, []string{"net: host"}, visible(cmd))

		cmd.Flags = append(cmd.Flags, &IntFlag{Name: "port", Category: "net"})
		assert.Equal(t, []string{"net: host port"}, visible(cmd))
	})

	t.Run("added after Run", func(t *testing.T) {
		cmd := &Command{HideHelp: true, Flags: []Flag{&StringFlag{Name: "host", Category: "net"}}, Action: noop}
		mustRun(t, cmd)
		cmd.Flags = append(cmd.Flags, &IntFlag{Name: "port", Category: "net"}, &StringFlag{Name: "name"})
		assert.Equal(t, []string{": name", "net: host port"}, visible(cmd))
	})
}
