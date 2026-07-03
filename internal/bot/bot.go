package bot

import (
	"log"
	"strings"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"keywordsbot/internal/config"
	"keywordsbot/internal/store"
)

// userState tracks what the bot is expecting from a user.
type userState struct {
	Action string // e.g. "subscribe", "unsubscribe", "addsource", "removesource"
}

// Bot is the main Telegram bot application for handling user commands.
type Bot struct {
	API    *tgbotapi.BotAPI
	cfg    *config.Config
	store  *store.Store
	states map[int64]*userState
	mu     sync.Mutex
}

// New creates a new Bot instance.
func New(cfg *config.Config, store *store.Store) (*Bot, error) {
	api, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		return nil, err
	}

	log.Printf("[bot] authorized as @%s", api.Self.UserName)

	// Register command menu.
	commands := []tgbotapi.BotCommand{
		{Command: "subscribe", Description: "订阅关键词"},
		{Command: "batchsubscribe", Description: "批量订阅关键词"},
		{Command: "unsubscribe", Description: "取消订阅关键词"},
		{Command: "batchunsubscribe", Description: "批量取消订阅"},
		{Command: "list", Description: "查看订阅列表"},
		{Command: "sources", Description: "查看监控源列表"},
		{Command: "addsource", Description: "添加 RSS 监控源"},
		{Command: "removesource", Description: "移除监控源"},
		{Command: "help", Description: "帮助"},
	}
	cmdCfg := tgbotapi.NewSetMyCommands(commands...)
	if _, err := api.Request(cmdCfg); err != nil {
		log.Printf("[bot] warning: failed to set commands menu: %v", err)
	}

	return &Bot{
		API:    api,
		cfg:    cfg,
		store:  store,
		states: make(map[int64]*userState),
	}, nil
}

// Run starts the bot's main event loop for handling private commands.
func (b *Bot) Run() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := b.API.GetUpdatesChan(u)

	log.Println("[bot] started, listening for commands...")

	for update := range updates {
		// Only handle private messages (commands).
		if update.Message != nil && update.Message.Chat.IsPrivate() {
			go b.handleMessage(update.Message)
		}
	}
}

// handleMessage dispatches private message commands.
func (b *Bot) handleMessage(msg *tgbotapi.Message) {
	// If not a command, check if we're waiting for input.
	if !msg.IsCommand() {
		b.handleTextInput(msg)
		return
	}

	// Clear any pending state when a new command is issued.
	b.clearState(msg.From.ID)

	switch msg.Command() {
	case "start":
		b.handleStart(msg)
	case "help":
		b.handleHelp(msg)
	case "subscribe", "sub":
		b.handleSubscribe(msg)
	case "batchsubscribe", "batchsub":
		b.handleBatchSubscribe(msg)
	case "unsubscribe", "unsub":
		b.handleUnsubscribe(msg)
	case "batchunsubscribe", "batchunsub":
		b.handleBatchUnsubscribe(msg)
	case "list":
		b.handleList(msg)
	case "addsource":
		b.handleAddSource(msg)
	case "removesource":
		b.handleRemoveSource(msg)
	case "sources":
		b.handleSources(msg)
	default:
		b.sendReply(msg.Chat.ID, "未知命令，使用 /help 查看可用命令。")
	}
}

// handleTextInput processes plain text messages as follow-up input.
func (b *Bot) handleTextInput(msg *tgbotapi.Message) {
	b.mu.Lock()
	state, ok := b.states[msg.From.ID]
	b.mu.Unlock()

	if !ok || state == nil {
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	// Clear state first to avoid loops.
	action := state.Action
	b.clearState(msg.From.ID)

	switch action {
	case "subscribe":
		b.doSubscribe(msg.Chat.ID, msg.From.ID, text)
	case "batchsubscribe":
		b.doBatchSubscribe(msg.Chat.ID, msg.From.ID, text)
	case "unsubscribe":
		b.doUnsubscribe(msg.Chat.ID, msg.From.ID, text)
	case "batchunsubscribe":
		b.doBatchUnsubscribe(msg.Chat.ID, msg.From.ID, text)
	case "addsource":
		b.doAddSource(msg.Chat.ID, text)
	case "removesource":
		b.doRemoveSource(msg.Chat.ID, text)
	}
}

// setState sets a pending action for a user.
func (b *Bot) setState(userID int64, action string) {
	b.mu.Lock()
	b.states[userID] = &userState{Action: action}
	b.mu.Unlock()
}

// clearState removes a pending action for a user.
func (b *Bot) clearState(userID int64) {
	b.mu.Lock()
	delete(b.states, userID)
	b.mu.Unlock()
}

// sendReply sends a text reply to the given chat.
func (b *Bot) sendReply(chatID int64, text string) {
	reply := tgbotapi.NewMessage(chatID, text)
	reply.ParseMode = tgbotapi.ModeMarkdown
	if _, err := b.API.Send(reply); err != nil {
		log.Printf("[bot] error sending message to %d: %v", chatID, err)
	}
}

// escapeMarkdown escapes special Markdown characters for Telegram MarkdownV1.
func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer(
		"_", "\\_",
		"*", "\\*",
		"`", "\\`",
	)
	return replacer.Replace(s)
}
