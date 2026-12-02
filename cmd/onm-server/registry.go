package main

import (
	"context"
	"fmt"
	"io"
	"sort"
)

// Command is one onm-server sub-command. Each command lives in its own file
// cmd_<name>.go and registers itself from init(); main.go never changes when
// a command is added.
type Command struct {
	Name    string
	Summary string
	// Run executes the command and returns the process exit code.
	Run func(ctx context.Context, args []string, stdout, stderr io.Writer) int
}

var commands = map[string]Command{}

// Register adds a command to the registry. It is meant to be called from
// init() and panics on an empty name, a nil Run or a duplicate name, because
// those are programming errors.
func Register(c Command) {
	if c.Name == "" || c.Run == nil {
		panic("onm-server: Register requires a name and a Run function")
	}
	if _, dup := commands[c.Name]; dup {
		panic(fmt.Sprintf("onm-server: command %q registered twice", c.Name))
	}
	commands[c.Name] = c
}

// lookup returns the named command.
func lookup(name string) (Command, bool) {
	c, ok := commands[name]
	return c, ok
}

// sorted returns all commands ordered by name.
func sorted() []Command {
	out := make([]Command, 0, len(commands))
	for _, c := range commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
