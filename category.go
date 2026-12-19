package cli

import (
	"cmp"
	"slices"
)

// CommandCategories interface allows for category manipulation
type CommandCategories interface {
	// AddCommand adds a command to a category, creating a new category if necessary.
	AddCommand(category string, command *Command)
	// Categories returns a slice of categories sorted by name
	Categories() []CommandCategory
}

type commandCategories []*commandCategory

func newCommandCategories(cmd *Command) CommandCategories {
	categories := &commandCategories{}
	for _, subCmd := range cmd.Commands {
		// Like VisibleCommands, a subcommand's help leaves out the help command.
		if cmd.parent != nil && subCmd.Name == helpName {
			continue
		}
		categories.AddCommand(subCmd.Category, subCmd)
	}

	slices.SortFunc(*categories, func(a, b *commandCategory) int {
		return lexicographicCompare(a.name, b.name)
	})
	return categories
}

func (c *commandCategories) AddCommand(category string, command *Command) {
	for _, cat := range *c {
		if cat.name == category {
			cat.commands = append(cat.commands, command)
			return
		}
	}
	*c = append(*c, &commandCategory{name: category, commands: []*Command{command}})
}

func (c *commandCategories) Categories() []CommandCategory {
	ret := make([]CommandCategory, len(*c))
	for i, cat := range *c {
		ret[i] = cat
	}
	return ret
}

// CommandCategory is a category containing commands.
type CommandCategory interface {
	// Name returns the category name string
	Name() string
	// VisibleCommands returns a slice of the Commands that are visible, omitting
	// hidden commands and commands with a hidden ancestor. Checking ancestors
	// requires initialized parent links (set by Run, Walk, or internal command
	// setup).
	VisibleCommands() []*Command
}

type commandCategory struct {
	name     string
	commands []*Command
}

func (c *commandCategory) Name() string {
	return c.name
}

func (c *commandCategory) VisibleCommands() []*Command {
	return visibleCommands(c.commands)
}

func visibleCommands(commands []*Command) []*Command {
	var visible []*Command
	for _, command := range commands {
		if !command.isHidden() {
			visible = append(visible, command)
		}
	}
	return visible
}

// FlagCategories interface allows for category manipulation
type FlagCategories interface {
	// AddFlags adds a flag to a category, creating a new category if necessary.
	AddFlag(category string, fl Flag)
	// VisibleCategories returns a slice of visible flag categories sorted by name
	VisibleCategories() []VisibleFlagCategory
}

type defaultFlagCategories struct {
	m map[string]*defaultVisibleFlagCategory
}

func newFlagCategories() FlagCategories {
	return &defaultFlagCategories{
		m: map[string]*defaultVisibleFlagCategory{},
	}
}

// newFlagCategoriesFromFlags sorts the visible flags into their categories. If
// no flag has one, there are no categories at all.
func newFlagCategoriesFromFlags(fs []Flag) FlagCategories {
	fc := newFlagCategories()
	fs = visibleFlags(fs)
	categorized := false
	for _, f := range fs {
		categorized = categorized || categoryOf(f) != ""
	}
	if categorized {
		for _, f := range fs {
			fc.AddFlag(categoryOf(f), f)
		}
	}
	return fc
}

func categoryOf(f Flag) string {
	if cf, ok := f.(CategorizableFlag); ok {
		return cf.GetCategory()
	}
	return ""
}

func (f *defaultFlagCategories) AddFlag(category string, fl Flag) {
	if _, ok := f.m[category]; !ok {
		f.m[category] = &defaultVisibleFlagCategory{name: category, m: map[string]Flag{}}
	}

	f.m[category].m[fl.String()] = fl
}

func (f *defaultFlagCategories) VisibleCategories() []VisibleFlagCategory {
	ret := []VisibleFlagCategory{}
	for _, name := range sortedKeys(f.m, lexicographicCompare) {
		ret = append(ret, f.m[name])
	}
	return ret
}

// VisibleFlagCategory is a category containing flags.
type VisibleFlagCategory interface {
	// Name returns the category name string
	Name() string
	// Flags returns a slice of VisibleFlag sorted by name
	Flags() []Flag
}

type defaultVisibleFlagCategory struct {
	name string
	m    map[string]Flag
}

func (fc *defaultVisibleFlagCategory) Name() string {
	return fc.name
}

func (fc *defaultVisibleFlagCategory) Flags() []Flag {
	byName := func(a, b string) int {
		return cmp.Or(lexicographicCompare(firstName(fc.m[a]), firstName(fc.m[b])), cmp.Compare(a, b))
	}
	ret := []Flag{}
	for _, text := range sortedKeys(fc.m, byName) {
		if f := fc.m[text]; isVisible(f) {
			ret = append(ret, f)
		}
	}
	return ret
}
