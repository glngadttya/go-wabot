package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type bot struct {
	cfg    config
	log    *slog.Logger
	client *whatsmeow.Client
}

func main() {
	cfg := loadConfig()
	log := newLogger(cfg.logLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b, err := newBot(ctx, cfg, log)
	if err != nil {
		log.Error("gagal menyiapkan bot", "error", err)
		os.Exit(1)
	}

	if err := b.run(ctx); err != nil {
		log.Error("bot berhenti", "error", err)
		os.Exit(1)
	}

	log.Info("bot berhenti dengan normal")
}

func newBot(ctx context.Context, cfg config, log *slog.Logger) (*bot, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.sessionDB), 0o755); err != nil {
		return nil, fmt.Errorf("membuat folder database: %w", err)
	}

	container, err := sqlstore.New(ctx, "sqlite3", "file:"+cfg.sessionDB+"?_foreign_keys=on", waLog.Noop)
	if err != nil {
		return nil, fmt.Errorf("membuka database: %w", err)
	}

	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("mengambil device: %w", err)
	}

	b := &bot{
		cfg:    cfg,
		log:    log,
		client: whatsmeow.NewClient(device, waLog.Noop),
	}
	b.client.AddEventHandler(b.handleEvent)

	return b, nil
}

func (b *bot) run(ctx context.Context) error {
	if b.client.Store.ID == nil {
		if err := b.login(ctx); err != nil {
			return err
		}
	} else {
		if err := b.client.Connect(); err != nil {
			return fmt.Errorf("connect: %w", err)
		}
		b.log.Info("terhubung memakai session tersimpan", "jid", b.client.Store.ID.String())
	}

	<-ctx.Done()
	b.client.Disconnect()
	return nil
}

func (b *bot) login(ctx context.Context) error {
	if b.cfg.pairingPhone != "" {
		return b.loginPairing(ctx)
	}
	return b.loginQR(ctx)
}

func (b *bot) loginPairing(ctx context.Context) error {
	if err := b.client.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	code, err := b.client.PairPhone(ctx, b.cfg.pairingPhone, true, whatsmeow.PairClientChrome, b.cfg.pairingName)
	if err != nil {
		return fmt.Errorf("minta pairing code: %w", err)
	}

	b.log.Info("masukkan kode ini di WhatsApp > Perangkat Tertaut",
		"phone", b.cfg.pairingPhone,
		"code", code,
	)
	return nil
}

func (b *bot) loginQR(ctx context.Context) error {
	qrChan, err := b.client.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("membuat QR channel: %w", err)
	}

	if err := b.client.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	for item := range qrChan {
		switch item.Event {
		case "code":
			fmt.Print("\nScan QR dengan WhatsApp > Perangkat Tertaut:\n\n")
			qrterminal.GenerateWithConfig(item.Code, qrterminal.Config{
				Level:      qrterminal.L,
				Writer:     os.Stdout,
				HalfBlocks: true,
			})
		case "success":
			b.log.Info("login berhasil")
		case "timeout":
			return errors.New("QR timeout, jalankan ulang bot")
		}
	}

	return nil
}

func (b *bot) handleEvent(evt any) {
	switch v := evt.(type) {
	case *events.Message:
		b.onMessage(v)
	case *events.Connected:
		b.log.Info("WhatsApp terhubung")
	case *events.Disconnected:
		b.log.Warn("WhatsApp terputus")
	case *events.LoggedOut:
		b.log.Warn("session logout, perlu login ulang", "reason", v.Reason)
	}
}

func (b *bot) onMessage(evt *events.Message) {
	if evt.Info.IsFromMe || evt.Info.Chat.String() == "status@broadcast" {
		return
	}

	text := extractText(evt.Message)
	if text == "" {
		return
	}

	// Bisa pakai prefix atau tanpa prefix, tergantung allowNoPrefix.
	var body string
	if b.cfg.prefix != "" && strings.HasPrefix(text, b.cfg.prefix) {
		body = strings.TrimSpace(strings.TrimPrefix(text, b.cfg.prefix))
	} else if b.cfg.allowNoPrefix {
		body = strings.TrimSpace(text)
	} else {
		return
	}

	if body == "" {
		return
	}

	parts := strings.Fields(body)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c := &commandCtx{
		client:   b.client,
		botName:  b.cfg.botName,
		chat:     evt.Info.Chat,
		sender:   evt.Info.Sender,
		prefix:   b.cfg.prefix,
		command:  strings.ToLower(parts[0]),
		args:     parts[1:],
		text:     strings.Join(parts[1:], " "),
		isGroup:  evt.Info.IsGroup,
		pushName: evt.Info.PushName,
	}

	if err := handleCommand(ctx, c); err != nil {
		b.log.Error("command gagal", "command", c.command, "error", err)
		_ = c.reply(ctx, "Terjadi kesalahan saat menjalankan command.")
	}
}

func extractText(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	if v := msg.GetConversation(); v != "" {
		return v
	}
	if v := msg.GetExtendedTextMessage().GetText(); v != "" {
		return v
	}
	if v := msg.GetImageMessage().GetCaption(); v != "" {
		return v
	}
	if v := msg.GetVideoMessage().GetCaption(); v != "" {
		return v
	}
	if v := msg.GetDocumentMessage().GetCaption(); v != "" {
		return v
	}
	return ""
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
