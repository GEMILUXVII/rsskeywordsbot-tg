package bot

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// handleStart sends a welcome message.
func (b *Bot) handleStart(msg *tgbotapi.Message) {
	text := `*关键词订阅机器人*

定时监控 RSS 源的新帖，匹配关键词后自动推送给你。

使用 /subscribe <关键词> 开始订阅
使用 /batchsubscribe 批量订阅
使用 /help 查看所有命令`

	b.sendReply(msg.Chat.ID, text)
}

// handleHelp sends a help message.
func (b *Bot) handleHelp(msg *tgbotapi.Message) {
	text := `*命令列表*

*订阅管理*
/subscribe <关键词> - 订阅关键词
/batchsubscribe <关键词列表> - 批量订阅
/unsubscribe <关键词> - 取消订阅
/batchunsubscribe <关键词列表> - 批量取消订阅
/list - 查看当前订阅

*快捷命令*
/sub /unsub - 同上
/batchsub /batchunsub - 同上`

	if b.cfg.IsAdmin(msg.From.ID) {
		text += `

*管理*
/addsource <RSS URL> - 添加监控源
/removesource <ID> - 移除监控源
/sources - 查看监控源列表`
	}

	b.sendReply(msg.Chat.ID, text)
}

// handleSubscribe adds a keyword subscription.
func (b *Bot) handleSubscribe(msg *tgbotapi.Message) {
	keyword := strings.TrimSpace(msg.CommandArguments())
	if keyword == "" {
		b.setState(msg.From.ID, "subscribe")
		b.sendReply(msg.Chat.ID, "请输入要订阅的关键词：")
		return
	}

	if len([]rune(keyword)) > 100 {
		b.sendReply(msg.Chat.ID, "关键词过长，最多 100 个字符。")
		return
	}

	if err := b.store.AddKeyword(msg.From.ID, keyword); err != nil {
		log.Printf("[handler] error adding keyword for user %d: %v", msg.From.ID, err)
		b.sendReply(msg.Chat.ID, "订阅失败，请稍后重试。")
		return
	}

	b.sendReply(msg.Chat.ID, fmt.Sprintf("已订阅: %s", escapeMarkdown(keyword)))
}

// handleBatchSubscribe adds multiple keyword subscriptions.
func (b *Bot) handleBatchSubscribe(msg *tgbotapi.Message) {
	text := strings.TrimSpace(msg.CommandArguments())
	if text == "" {
		b.setState(msg.From.ID, "batchsubscribe")
		b.sendReply(msg.Chat.ID, "请输入要批量订阅的关键词，支持换行、逗号或分号分隔：")
		return
	}

	b.doBatchSubscribe(msg.Chat.ID, msg.From.ID, text)
}

// handleUnsubscribe removes a keyword subscription.
func (b *Bot) handleUnsubscribe(msg *tgbotapi.Message) {
	keyword := strings.TrimSpace(msg.CommandArguments())
	if keyword == "" {
		b.setState(msg.From.ID, "unsubscribe")
		b.sendReply(msg.Chat.ID, "请输入要取消的关键词：")
		return
	}

	if err := b.store.RemoveKeyword(msg.From.ID, keyword); err != nil {
		b.sendReply(msg.Chat.ID, fmt.Sprintf("未找到关键词 %s 的订阅。", escapeMarkdown(keyword)))
		return
	}

	b.sendReply(msg.Chat.ID, fmt.Sprintf("已取消订阅: %s", escapeMarkdown(keyword)))
}

// handleBatchUnsubscribe removes multiple keyword subscriptions.
func (b *Bot) handleBatchUnsubscribe(msg *tgbotapi.Message) {
	text := strings.TrimSpace(msg.CommandArguments())
	if text == "" {
		b.setState(msg.From.ID, "batchunsubscribe")
		b.sendReply(msg.Chat.ID, "请输入要批量取消的关键词，支持换行、逗号或分号分隔：")
		return
	}

	b.doBatchUnsubscribe(msg.Chat.ID, msg.From.ID, text)
}

// handleList shows all keyword subscriptions for the user.
func (b *Bot) handleList(msg *tgbotapi.Message) {
	keywords, err := b.store.ListKeywords(msg.From.ID)
	if err != nil {
		log.Printf("[handler] error listing keywords for user %d: %v", msg.From.ID, err)
		b.sendReply(msg.Chat.ID, "查询失败，请稍后重试。")
		return
	}

	if len(keywords) == 0 {
		b.sendReply(msg.Chat.ID, "暂无订阅。\n使用 `/subscribe 关键词` 开始。")
		return
	}

	var sb strings.Builder
	sb.WriteString("*当前订阅*\n\n")
	for i, kw := range keywords {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, escapeMarkdown(kw.Keyword)))
	}
	sb.WriteString(fmt.Sprintf("\n共 %d 个", len(keywords)))

	b.sendReply(msg.Chat.ID, sb.String())
}

// handleAddSource adds an RSS source (admin only).
func (b *Bot) handleAddSource(msg *tgbotapi.Message) {
	if !b.cfg.IsAdmin(msg.From.ID) {
		b.sendReply(msg.Chat.ID, "仅限管理员。")
		return
	}

	arg := strings.TrimSpace(msg.CommandArguments())
	if arg == "" {
		b.setState(msg.From.ID, "addsource")
		b.sendReply(msg.Chat.ID, "请输入 RSS 源地址：")
		return
	}

	if !strings.HasPrefix(arg, "http://") && !strings.HasPrefix(arg, "https://") {
		b.sendReply(msg.Chat.ID, "请提供有效的 URL（以 http:// 或 https:// 开头）。")
		return
	}

	// Extract domain as name.
	name := arg
	parts := strings.Split(arg, "/")
	for _, p := range parts {
		if strings.Contains(p, ".") && !strings.HasPrefix(p, "http") {
			name = p
			break
		}
	}

	if err := b.store.AddSource(name, arg); err != nil {
		log.Printf("[handler] error adding source: %v", err)
		b.sendReply(msg.Chat.ID, "添加失败，请稍后重试。")
		return
	}

	b.sendReply(msg.Chat.ID, fmt.Sprintf("已添加: %s", escapeMarkdown(arg)))
}

// handleRemoveSource removes an RSS source (admin only).
func (b *Bot) handleRemoveSource(msg *tgbotapi.Message) {
	if !b.cfg.IsAdmin(msg.From.ID) {
		b.sendReply(msg.Chat.ID, "仅限管理员。")
		return
	}

	arg := strings.TrimSpace(msg.CommandArguments())
	if arg == "" {
		b.setState(msg.From.ID, "removesource")
		b.sendReply(msg.Chat.ID, "请输入要移除的源 ID（使用 /sources 查看）：")
		return
	}

	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		b.sendReply(msg.Chat.ID, "无效的 ID。")
		return
	}

	if err := b.store.RemoveSource(id); err != nil {
		b.sendReply(msg.Chat.ID, fmt.Sprintf("源 #%d 不存在。", id))
		return
	}

	b.sendReply(msg.Chat.ID, fmt.Sprintf("已移除源 #%d", id))
}

// handleSources lists all monitored RSS sources (admin only).
func (b *Bot) handleSources(msg *tgbotapi.Message) {
	if !b.cfg.IsAdmin(msg.From.ID) {
		b.sendReply(msg.Chat.ID, "仅限管理员。")
		return
	}

	sources, err := b.store.ListSources()
	if err != nil {
		log.Printf("[handler] error listing sources: %v", err)
		b.sendReply(msg.Chat.ID, "查询失败，请稍后重试。")
		return
	}

	if len(sources) == 0 {
		b.sendReply(msg.Chat.ID, "暂无监控源。\n使用 `/addsource URL` 添加。")
		return
	}

	var sb strings.Builder
	sb.WriteString("*监控源列表*\n\n")
	for _, src := range sources {
		sb.WriteString(fmt.Sprintf("#%d %s\n%s\n\n", src.ID, escapeMarkdown(src.Name), escapeMarkdown(src.URL)))
	}
	sb.WriteString(fmt.Sprintf("共 %d 个", len(sources)))

	b.sendReply(msg.Chat.ID, sb.String())
}

// --- Core action methods (called from both commands and text input) ---

// doSubscribe adds a keyword subscription.
func (b *Bot) doSubscribe(chatID int64, userID int64, keyword string) {
	if len([]rune(keyword)) > 100 {
		b.sendReply(chatID, "关键词过长，最多 100 个字符。")
		return
	}

	if err := b.store.AddKeyword(userID, keyword); err != nil {
		log.Printf("[handler] error adding keyword for user %d: %v", userID, err)
		b.sendReply(chatID, "订阅失败，请稍后重试。")
		return
	}

	b.sendReply(chatID, fmt.Sprintf("已订阅: %s", escapeMarkdown(keyword)))
}

// doBatchSubscribe adds multiple keyword subscriptions.
func (b *Bot) doBatchSubscribe(chatID int64, userID int64, text string) {
	keywords := splitKeywordList(text)
	if len(keywords) == 0 {
		b.sendReply(chatID, "没有识别到有效关键词。")
		return
	}
	if len(keywords) > 100 {
		b.sendReply(chatID, "一次最多批量订阅 100 个关键词。")
		return
	}

	added := 0
	var invalid []string
	for _, keyword := range keywords {
		if len([]rune(keyword)) > 100 {
			invalid = append(invalid, keyword)
			continue
		}
		if err := b.store.AddKeyword(userID, keyword); err != nil {
			log.Printf("[handler] error adding keyword for user %d: %v", userID, err)
			b.sendReply(chatID, "批量订阅失败，请稍后重试。")
			return
		}
		added++
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("批量订阅完成，已处理 %d 个关键词。", added))
	if len(invalid) > 0 {
		sb.WriteString(fmt.Sprintf("\n%d 个关键词超过 100 个字符，已跳过。", len(invalid)))
	}
	b.sendReply(chatID, sb.String())
}

// doUnsubscribe removes a keyword subscription.
func (b *Bot) doUnsubscribe(chatID int64, userID int64, keyword string) {
	if err := b.store.RemoveKeyword(userID, keyword); err != nil {
		b.sendReply(chatID, fmt.Sprintf("未找到关键词 %s 的订阅。", escapeMarkdown(keyword)))
		return
	}

	b.sendReply(chatID, fmt.Sprintf("已取消订阅: %s", escapeMarkdown(keyword)))
}

// doBatchUnsubscribe removes multiple keyword subscriptions.
func (b *Bot) doBatchUnsubscribe(chatID int64, userID int64, text string) {
	keywords := splitKeywordList(text)
	if len(keywords) == 0 {
		b.sendReply(chatID, "没有识别到有效关键词。")
		return
	}
	if len(keywords) > 100 {
		b.sendReply(chatID, "一次最多批量取消 100 个关键词。")
		return
	}

	removed := 0
	missing := 0
	for _, keyword := range keywords {
		if err := b.store.RemoveKeyword(userID, keyword); err != nil {
			missing++
			continue
		}
		removed++
	}

	b.sendReply(chatID, fmt.Sprintf("批量取消完成，已取消 %d 个，未找到 %d 个。", removed, missing))
}

// doAddSource adds an RSS source.
func (b *Bot) doAddSource(chatID int64, url string) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		b.sendReply(chatID, "请提供有效的 URL（以 http:// 或 https:// 开头）。")
		return
	}

	name := url
	parts := strings.Split(url, "/")
	for _, p := range parts {
		if strings.Contains(p, ".") && !strings.HasPrefix(p, "http") {
			name = p
			break
		}
	}

	if err := b.store.AddSource(name, url); err != nil {
		log.Printf("[handler] error adding source: %v", err)
		b.sendReply(chatID, "添加失败，请稍后重试。")
		return
	}

	b.sendReply(chatID, fmt.Sprintf("已添加: %s", escapeMarkdown(url)))
}

// doRemoveSource removes an RSS source.
func (b *Bot) doRemoveSource(chatID int64, idStr string) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		b.sendReply(chatID, "无效的 ID。")
		return
	}

	if err := b.store.RemoveSource(id); err != nil {
		b.sendReply(chatID, fmt.Sprintf("源 #%d 不存在。", id))
		return
	}

	b.sendReply(chatID, fmt.Sprintf("已移除源 #%d", id))
}

func splitKeywordList(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case '\n', '\r', ',', '，', ';', '；':
			return true
		default:
			return false
		}
	})

	seen := make(map[string]bool)
	keywords := make([]string, 0, len(fields))
	for _, field := range fields {
		keyword := strings.TrimSpace(field)
		if keyword == "" {
			continue
		}
		key := strings.ToLower(keyword)
		if seen[key] {
			continue
		}
		seen[key] = true
		keywords = append(keywords, keyword)
	}
	return keywords
}
