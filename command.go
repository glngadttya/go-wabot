package main

import (
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"

	"go-bot/lib"
)

// commandCtx berisi data yang dikirim ke setiap command.
type commandCtx struct {
	client   *whatsmeow.Client
	botName  string
	chat     types.JID
	sender   types.JID
	prefix   string
	command  string
	args     []string
	text     string
	isGroup  bool
	pushName string
}

func (c *commandCtx) reply(ctx context.Context, text string) error {
	return lib.SendText(ctx, c.client, c.chat, text)
}

// handleCommand adalah tempat semua command didaftarkan, pakai switch/case.
func handleCommand(ctx context.Context, c *commandCtx) error {
	switch c.command {
	case "listmenu", "menu":
		return listMenu(ctx, c)
	}
	return nil
}

func listMenu(ctx context.Context, c *commandCtx) error {
	name := c.pushName
	if strings.TrimSpace(name) == "" {
		name = c.sender.User
	}
	if strings.TrimSpace(name) == "" {
		name = "kak"
	}

	botName := strings.ToUpper(c.botName)

	mode := "private"
	if c.isGroup {
		mode = "grup"
	}

	text := fmt.Sprintf(`Halo %s 👋

*MENU %s*

┌─ Info
│  Prefix : %s
│  Mode   : %s
└─

┌─ Umum
│  %slistmenu  — tampilkan menu ini
└─

_Fitur lain belum tersedia. Project sedang dibangun ulang dari awal._`,
		name, botName, c.prefix, mode, c.prefix,
	)

	return c.reply(ctx, text)
}
