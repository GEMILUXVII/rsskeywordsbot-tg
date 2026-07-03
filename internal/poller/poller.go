package poller

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"keywordsbot/internal/matcher"
	"keywordsbot/internal/store"
)

// RSS feed structures.
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title string    `xml:"title"`
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	GUID        string `xml:"guid"`
	Category    string `xml:"category"`
	Creator     string `xml:"creator"`
	PubDate     string `xml:"pubDate"`
}

// Poller periodically fetches RSS feeds and matches keywords.
type Poller struct {
	bot      *tgbotapi.BotAPI
	store    *store.Store
	matcher  *matcher.Matcher
	interval time.Duration
	client   *http.Client
}

// New creates a new Poller.
func New(bot *tgbotapi.BotAPI, store *store.Store, matcher *matcher.Matcher, interval time.Duration) *Poller {
	return &Poller{
		bot:      bot,
		store:    store,
		matcher:  matcher,
		interval: interval,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Run starts the polling loop. It blocks until the context is cancelled.
func (p *Poller) Run(ctx context.Context) {
	log.Printf("[poller] starting with interval %s", p.interval)

	// Do an initial poll immediately.
	p.pollAll()

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	// Periodically clean old processed posts (every 6 hours).
	cleanTicker := time.NewTicker(6 * time.Hour)
	defer cleanTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("[poller] stopped")
			return
		case <-ticker.C:
			p.pollAll()
		case <-cleanTicker.C:
			if n, err := p.store.CleanOldPosts(7 * 24 * time.Hour); err != nil {
				log.Printf("[poller] error cleaning old posts: %v", err)
			} else if n > 0 {
				log.Printf("[poller] cleaned %d old processed posts", n)
			}
		}
	}
}

// pollAll fetches all RSS sources and processes new posts.
func (p *Poller) pollAll() {
	sources, err := p.store.ListSources()
	if err != nil {
		log.Printf("[poller] error listing sources: %v", err)
		return
	}

	if len(sources) == 0 {
		return
	}

	// Get all keyword subscriptions once.
	keywordUsers, err := p.store.GetAllKeywords()
	if err != nil {
		log.Printf("[poller] error getting keywords: %v", err)
		return
	}

	if len(keywordUsers) == 0 {
		return
	}

	for _, src := range sources {
		p.pollSource(src, keywordUsers)
	}
}

// pollSource fetches and processes a single RSS source.
func (p *Poller) pollSource(src store.Source, keywordUsers map[string][]int64) {
	feed, err := p.fetchRSS(src.URL)
	if err != nil {
		log.Printf("[poller] error fetching %s (%s): %v", src.Name, src.URL, err)
		return
	}

	newPosts := 0
	for _, item := range feed.Channel.Items {
		guid := item.GUID
		if guid == "" {
			guid = item.Link
		}
		if guid == "" {
			continue
		}

		// Check if already processed.
		processed, err := p.store.IsPostProcessed(src.ID, guid)
		if err != nil {
			log.Printf("[poller] error checking post %s: %v", guid, err)
			continue
		}
		if processed {
			continue
		}

		newPosts++

		// Combine title and description for matching.
		// Strip HTML from description for cleaner matching.
		cleanDesc := stripHTML(item.Description)
		searchText := item.Title
		if cleanDesc != "" {
			searchText += " " + cleanDesc
		}

		// Find keyword matches.
		matches := p.matcher.FindMatches(searchText, keywordUsers)

		// Group matches by user.
		userMatches := make(map[int64][]string)
		for _, m := range matches {
			userMatches[m.UserID] = append(userMatches[m.UserID], m.Keyword)
		}

		// Send notifications.
		for userID, keywords := range userMatches {
			p.sendNotification(userID, src, item, keywords)
		}

		// Mark as processed.
		if err := p.store.MarkPostProcessed(src.ID, guid); err != nil {
			log.Printf("[poller] error marking post %s as processed: %v", guid, err)
		}
	}

	if newPosts > 0 {
		log.Printf("[poller] %s: processed %d new posts", src.Name, newPosts)
	}
}

// fetchRSS fetches and parses an RSS feed.
func (p *Poller) fetchRSS(url string) (*rssFeed, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; KeywordsBot/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml;q=0.9, */*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		detail := truncateRunes(stripHTML(string(body)), 160)
		if detail != "" {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, detail)
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("parse RSS: %w", err)
	}

	return &feed, nil
}

// sendNotification sends a keyword match notification to a user via Bot API.
func (p *Poller) sendNotification(userID int64, src store.Source, item rssItem, keywords []string) {
	sourceName := src.Name
	if sourceName == "" {
		sourceName = src.URL
	}

	// Build keyword display.
	keywordList := make([]string, len(keywords))
	for i, kw := range keywords {
		keywordList[i] = escapeMarkdown(kw)
	}

	// Build content preview from description, stripped of HTML.
	var preview string
	cleanDesc := stripHTML(item.Description)
	if cleanDesc != "" {
		if len([]rune(cleanDesc)) > 200 {
			cleanDesc = string([]rune(cleanDesc)[:200]) + "..."
		}
		preview = cleanDesc
	}

	// Parse publish time.
	var timeStr string
	if item.PubDate != "" {
		if t, err := time.Parse(time.RFC1123, item.PubDate); err == nil {
			timeStr = t.In(time.FixedZone("CST", 8*3600)).Format("01-02 15:04")
		} else if t, err := time.Parse(time.RFC1123Z, item.PubDate); err == nil {
			timeStr = t.In(time.FixedZone("CST", 8*3600)).Format("01-02 15:04")
		}
	}

	var msgText string
	secondLine := fmt.Sprintf("_%s_", escapeMarkdown(sourceName))
	if timeStr != "" {
		secondLine += " · " + timeStr
	}
	secondLine += " · 关键词: " + strings.Join(keywordList, ", ")

	msgText = fmt.Sprintf("*%s*\n%s",
		escapeMarkdown(item.Title),
		secondLine,
	)

	if preview != "" {
		msgText += fmt.Sprintf("\n\n%s", escapeMarkdown(preview))
	}

	if item.Link != "" {
		msgText += fmt.Sprintf("\n\n[查看原文 →](%s)", item.Link)
	}

	msg := tgbotapi.NewMessage(userID, msgText)
	msg.ParseMode = tgbotapi.ModeMarkdown
	msg.DisableWebPagePreview = true

	if _, err := p.bot.Send(msg); err != nil {
		log.Printf("[poller] error sending notification to user %d: %v", userID, err)
	} else {
		log.Printf("[poller] notified user %d for keywords %v from %s", userID, keywords, sourceName)
	}
}

// stripHTML removes HTML tags and decodes HTML entities from a string.
var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func stripHTML(s string) string {
	if s == "" {
		return ""
	}
	// Remove HTML tags.
	clean := htmlTagRe.ReplaceAllString(s, "")
	// Decode HTML entities.
	clean = html.UnescapeString(clean)
	// Collapse whitespace.
	clean = strings.Join(strings.Fields(clean), " ")
	return strings.TrimSpace(clean)
}

func truncateRunes(s string, limit int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "..."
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
