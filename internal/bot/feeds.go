package bot

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const feedPollInterval = 5 * time.Minute

var (
	feedTagRegexp    = regexp.MustCompile(`(?s)<[^>]*>`)
	feedSpacesRegexp = regexp.MustCompile(`\s+`)
)

func (b *Bot) registerFeeds() {
	b.addCommand(&Command{
		Name: "feed", Category: "Feeds",
		Description: "Announces new RSS, Atom and YouTube feed items in a channel.",
		Permissions: []string{"manageMessages", "manageChannels", "manageCommunity"},
		Run:         (*Bot).cmdFeed,
	})
}

func (b *Bot) cmdFeed(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		return b.feedList(c)
	case "add", "create":
		return b.feedAdd(c)
	case "remove", "delete", "del", "rm":
		return b.feedRemove(c)
	case "check", "poll", "refresh":
		return b.feedCheckCmd(c)
	case "help":
		b.reply(c, "**Feeds**\n`/feed add url:<url> channel:<#channel> [kind:<rss|youtube>] [name:<name>]` — announces new items\n`/feed list`\n`/feed remove feed_id:<n>`\n`/feed check` — checks all feeds now\nFor YouTube, give the channel ID (`UC...`) or its feed URL `https://www.youtube.com/feeds/videos.xml?channel_id=UC...`. RSS and Atom feeds work with the `rss` kind.")
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `add`, `list`, `remove`, `check` or `help`.")
		return nil
	}
}

func feedKindChoices() []mooted.Choice {
	return []mooted.Choice{ch("RSS / Atom feed", "rss"), ch("YouTube channel", "youtube")}
}

func normalizeFeedURL(kind, raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if kind == "youtube" {
		if strings.HasPrefix(raw, "UC") && len(raw) == 24 {
			return "https://www.youtube.com/feeds/videos.xml?channel_id=" + raw, ""
		}
		if i := strings.Index(raw, "youtube.com/channel/"); i >= 0 {
			rest := raw[i+len("youtube.com/channel/"):]
			if j := strings.IndexAny(rest, "/?#"); j >= 0 {
				rest = rest[:j]
			}
			if rest != "" {
				return "https://www.youtube.com/feeds/videos.xml?channel_id=" + rest, ""
			}
		}
		if strings.Contains(raw, "youtube.com/feeds/videos.xml") {
			return raw, ""
		}
		return "", "For YouTube, give a channel ID like `UC...` or the channel feed URL (youtube.com/feeds/videos.xml?channel_id=...)."
	}
	return raw, ""
}

func validateFeedURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("URL must start with http:// or https://")
	}
	return nil
}

func (b *Bot) feedList(c *CmdCtx) error {
	feeds, err := b.db.ListFeeds(c.CommunityID)
	if err != nil {
		return err
	}
	if len(feeds) == 0 {
		b.reply(c, "No feeds yet. Add one with `/feed add url:<url> channel:<#channel>`.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Feeds** (%d)\n", len(feeds))
	for _, f := range feeds {
		name := f.Name
		if name == "" {
			name = f.URL
		}
		checked := "never"
		if f.UpdatedAt > 0 {
			checked = formatUnixTime(f.UpdatedAt)
		} else if f.CreatedAt > 0 {
			checked = formatUnixTime(f.CreatedAt)
		}
		fmt.Fprintf(&sb, "`#%d` **%s** — %s → %s · %s · last checked %s\n", f.ID, truncate(name, 60), f.Kind, mentionChannel(f.ChannelID), truncate(f.URL, 120), checked)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) feedAdd(c *CmdCtx) error {
	// Slash args: add, url, channel, kind, name
	if len(c.Args) < 3 {
		b.reply(c, "Usage: `"+slashSubUsage("feed", "add")+"`")
		return nil
	}
	rawURL := strings.TrimSpace(c.Args[1])
	kind := "rss"
	if len(c.Args) > 3 && strings.TrimSpace(c.Args[3]) != "" {
		kind = strings.ToLower(strings.TrimSpace(c.Args[3]))
	}
	if kind != "rss" && kind != "youtube" {
		b.reply(c, "❌ Kind must be rss or youtube.")
		return nil
	}
	feedURL, errMsg := normalizeFeedURL(kind, rawURL)
	if errMsg != "" {
		b.reply(c, "❌ "+errMsg)
		return nil
	}
	if err := validateFeedURL(feedURL); err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	ch, err := b.findTextChannel(c.CommunityID, c.Args[2])
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	name := ""
	if len(c.Args) > 4 && c.Args[4] != "-" {
		name = truncate(strings.TrimSpace(c.Args[4]), 100)
	}
	for _, f := range mustFeeds(b, c.CommunityID) {
		if strings.EqualFold(f.URL, feedURL) && f.ChannelID == ch.ID {
			b.reply(c, fmt.Sprintf("❌ That feed is already set for %s as feed `#%d`.", mentionChannel(ch.ID), f.ID))
			return nil
		}
	}
	now := nowUnix()
	f := &store.Feed{
		CommunityID: c.CommunityID,
		ChannelID:   ch.ID,
		URL:         feedURL,
		Kind:        kind,
		Name:        name,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := b.db.AddFeed(f); err != nil {
		return err
	}
	// Read the current newest item so old items are not announced.
	if items, err := fetchFeedItems(b.httpClient, f.URL); err != nil {
		b.log.Warn("could not read new feed", "feed_id", f.ID, "url", f.URL, "err", err)
	} else if len(items) > 0 {
		_ = b.db.SetFeedState(f.ID, items[0].ID, now)
		f.LastID = items[0].ID
	}
	b.reply(c, fmt.Sprintf("✅ Added feed `#%d` (%s) for %s. New items will be posted there.", f.ID, kind, mentionChannel(ch.ID)))
	return nil
}

func mustFeeds(b *Bot, communityID int64) []store.Feed {
	feeds, err := b.db.ListFeeds(communityID)
	if err != nil {
		b.log.Warn("could not list feeds", "err", err)
		return nil
	}
	return feeds
}

func (b *Bot) feedRemove(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("feed", "remove")+"`")
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Args[1]), 10, 64)
	if err != nil || id < 1 {
		b.reply(c, "❌ Feed ID must be a number.")
		return nil
	}
	removed, err := b.db.DeleteFeed(c.CommunityID, id)
	if err != nil {
		return err
	}
	if !removed {
		b.reply(c, fmt.Sprintf("Could not find feed `#%d`.", id))
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Removed feed `#%d`.", id))
	return nil
}

func (b *Bot) feedCheckCmd(c *CmdCtx) error {
	feeds, err := b.db.ListFeeds(c.CommunityID)
	if err != nil {
		return err
	}
	if len(feeds) == 0 {
		b.reply(c, "No feeds yet.")
		return nil
	}
	newItems := 0
	for i := range feeds {
		n, err := b.checkFeed(&feeds[i])
		if err != nil {
			b.log.Warn("feed check failed", "feed_id", feeds[i].ID, "err", err)
			continue
		}
		newItems += n
	}
	b.reply(c, fmt.Sprintf("✅ Checked %d feed(s): %d new item(s) announced.", len(feeds), newItems))
	return nil
}

func (b *Bot) feedLoop(ctx context.Context) {
	ticker := time.NewTicker(feedPollInterval)
	defer ticker.Stop()
	b.processFeeds()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processFeeds()
		}
	}
}

func (b *Bot) processFeeds() {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in feed loop", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	feeds, err := b.db.ListAllFeeds()
	if err != nil {
		b.log.Warn("could not list feeds", "err", err)
		return
	}
	for i := range feeds {
		if !b.moduleActive(feeds[i].CommunityID, "feeds") {
			continue
		}
		if _, err := b.checkFeed(&feeds[i]); err != nil {
			b.log.Debug("feed poll failed", "feed_id", feeds[i].ID, "url", feeds[i].URL, "err", err)
		}
	}
}

// checkFeed fetches one feed, announces new items and saves the newest item ID.
func (b *Bot) checkFeed(f *store.Feed) (int, error) {
	items, err := fetchFeedItems(b.httpClient, f.URL)
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	now := nowUnix()
	newest := items[0]
	if f.LastID == "" {
		return 0, b.db.SetFeedState(f.ID, newest.ID, now)
	}
	if newest.ID == f.LastID {
		return 0, b.db.SetFeedState(f.ID, f.LastID, now)
	}
	idx := -1
	for i := range items {
		if items[i].ID == f.LastID {
			idx = i
			break
		}
	}
	var fresh []feedItem
	if idx < 0 {
		// No overlap with the last seen item: announce only the newest one.
		fresh = []feedItem{newest}
	} else {
		fresh = items[:idx]
	}
	if len(fresh) > 10 {
		fresh = fresh[:10]
	}
	// Send oldest first.
	for i := len(fresh) - 1; i >= 0; i-- {
		item := fresh[i]
		if err := b.sendFeedItem(f, &item); err != nil {
			b.log.Warn("could not send feed item", "feed_id", f.ID, "channel_id", f.ChannelID, "err", err)
		}
	}
	if err := b.db.SetFeedState(f.ID, newest.ID, now); err != nil {
		return 0, err
	}
	return len(fresh), nil
}

func (b *Bot) sendFeedItem(f *store.Feed, item *feedItem) error {
	color := guiEmbedColor
	if f.Kind == "youtube" {
		color = 0xff0000
	}
	source := f.Name
	if source == "" {
		source = item.Author
	}
	if source == "" {
		source = "Feed"
	}
	title := item.Title
	if title == "" {
		title = "New feed item"
	}
	embed := mooted.Embed{
		Title:       truncate(title, 256),
		Description: truncate(item.Summary, 4000),
		URL:         item.Link,
		Color:       mooted.Ptr(color),
		Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("%s · Feed #%d", truncate(source, 80), f.ID)},
	}
	if item.Published != "" {
		embed.Author = &mooted.EmbedAuthor{Name: truncate(item.Published, 200)}
	}
	return b.sendEmbed(f.ChannelID, embed)
}

// ---------------------------------------------------------------------------
// Feed parsing

type feedItem struct {
	ID        string
	Title     string
	Link      string
	Summary   string
	Author    string
	Published string
}

type rssDocument struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
			Author      string `xml:"author"`
		} `xml:"item"`
	} `xml:"channel"`
}

type atomDocument struct {
	XMLName xml.Name `xml:"feed"`
	Title   string   `xml:"title"`
	Entries []struct {
		Title   string `xml:"title"`
		ID      string `xml:"id"`
		Updated string `xml:"updated"`
		Pub     string `xml:"published"`
		Summary string `xml:"summary"`
		Content string `xml:"content"`
		Author  struct {
			Name string `xml:"name"`
		} `xml:"author"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

func cleanFeedText(s string) string {
	s = html.UnescapeString(s)
	s = feedTagRegexp.ReplaceAllString(s, " ")
	s = feedSpacesRegexp.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func fetchFeedItems(client *http.Client, feedURL string) ([]feedItem, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "YAGPMB/1.0 (feed reader)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, */*")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("feed returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return parseFeedBytes(body)
}

func parseFeedBytes(body []byte) ([]feedItem, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("empty feed response")
	}
	// Find the root element name without decoding the whole document twice.
	root := ""
	dec := xml.NewDecoder(bytes.NewReader(trimmed))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			root = strings.ToLower(se.Name.Local)
			break
		}
	}
	if root == "rss" || root == "rdf" {
		var doc rssDocument
		// RDF feeds wrap items outside <channel>; try the common forms.
		if err := xml.Unmarshal(trimmed, &doc); err != nil {
			return nil, err
		}
		items := make([]feedItem, 0, len(doc.Channel.Items))
		for _, raw := range doc.Channel.Items {
			link := strings.TrimSpace(raw.Link)
			id := strings.TrimSpace(raw.GUID)
			if id == "" {
				id = link
			}
			if id == "" {
				id = strings.TrimSpace(raw.Title)
			}
			if id == "" {
				continue
			}
			items = append(items, feedItem{
				ID:        id,
				Title:     cleanFeedText(raw.Title),
				Link:      link,
				Summary:   truncate(cleanFeedText(raw.Description), 2000),
				Author:    cleanFeedText(raw.Author),
				Published: strings.TrimSpace(raw.PubDate),
			})
		}
		if len(items) == 0 && root == "rdf" {
			var rdf struct {
				Items []struct {
					Title       string `xml:"title"`
					Link        string `xml:"link"`
					About       string `xml:"about,attr"`
					Description string `xml:"description"`
					Date        string `xml:"date"`
					Creator     string `xml:"creator"`
				} `xml:"item"`
			}
			if err := xml.Unmarshal(trimmed, &rdf); err == nil {
				for _, raw := range rdf.Items {
					id := strings.TrimSpace(raw.About)
					if id == "" {
						id = strings.TrimSpace(raw.Link)
					}
					if id == "" {
						id = strings.TrimSpace(raw.Title)
					}
					if id == "" {
						continue
					}
					items = append(items, feedItem{
						ID:        id,
						Title:     cleanFeedText(raw.Title),
						Link:      strings.TrimSpace(raw.Link),
						Summary:   truncate(cleanFeedText(raw.Description), 2000),
						Author:    cleanFeedText(raw.Creator),
						Published: strings.TrimSpace(raw.Date),
					})
				}
			}
		}
		return items, nil
	}
	if root == "feed" {
		var doc atomDocument
		if err := xml.Unmarshal(trimmed, &doc); err != nil {
			return nil, err
		}
		items := make([]feedItem, 0, len(doc.Entries))
		for _, raw := range doc.Entries {
			id := strings.TrimSpace(raw.ID)
			link := ""
			for _, l := range raw.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = strings.TrimSpace(l.Href)
					break
				}
			}
			if link == "" && len(raw.Links) > 0 {
				link = strings.TrimSpace(raw.Links[0].Href)
			}
			if id == "" {
				id = link
			}
			if id == "" {
				id = strings.TrimSpace(raw.Title)
			}
			if id == "" {
				continue
			}
			summary := raw.Summary
			if strings.TrimSpace(summary) == "" {
				summary = raw.Content
			}
			published := raw.Pub
			if strings.TrimSpace(published) == "" {
				published = raw.Updated
			}
			items = append(items, feedItem{
				ID:        id,
				Title:     cleanFeedText(raw.Title),
				Link:      link,
				Summary:   truncate(cleanFeedText(summary), 2000),
				Author:    cleanFeedText(raw.Author.Name),
				Published: strings.TrimSpace(published),
			})
		}
		return items, nil
	}
	return nil, fmt.Errorf("unsupported feed format (root element %q)", root)
}
