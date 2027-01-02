package bot

import (
	"strings"

	"github.com/nebuff/mooted-go"
)

// Command describes one built-in slash command handler.
type Command struct {
	Name        string
	Description string
	Category    string
	// Module is the feature module that must be enabled for this command.
	// Empty means the command is always available.
	Module string
	// Permissions lists Mooted permission names; holding any one is enough.
	// administrator always passes. Empty means everyone may use the command.
	Permissions []string
	Run         func(b *Bot, c *CmdCtx) error
}

// CmdCtx is the context passed to a command handler.
type CmdCtx struct {
	CommunityID int64
	ChannelID   int64
	Author      mooted.User
	Args        []string // command arguments built from the interaction options
	Rest        string   // raw text after the command name (used by cc add)
	command     *Command
	interaction *mooted.Interaction
	replied     bool
}

func (b *Bot) addCommand(cmd *Command) {
	name := strings.ToLower(cmd.Name)
	if cmd.Module == "" {
		cmd.Module = moduleForCommand(name)
	}
	b.commands[name] = cmd
	b.commandOrder = append(b.commandOrder, cmd)
}

func (b *Bot) lookupCommand(name string) *Command {
	return b.commands[strings.ToLower(name)]
}

func (b *Bot) registerHelp() {
	b.addCommand(&Command{
		Name:        "help",
		Description: "List all commands or show help for one command.",
		Category:    "General",
		Run: func(b *Bot, c *CmdCtx) error {
			b.reply(c, b.slashHelpFor(c))
			return nil
		},
	})
}
