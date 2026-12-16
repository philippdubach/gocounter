package main

import "strings"

// Channels put sources into a few groups. They are worked out when someone looks
// and not stored, so a source added here moves with its whole history.

type channel struct {
	name    string
	sources []string // Names from sourceNames, or the host or utm_source itself, in lower case.
	parts   []string // Any source that contains one of these.
}

// The first that fits counts. Direct visits have none.
var channels = []channel{
	{"AI assistants", []string{"chatgpt", "chat.openai.com", "claude", "perplexity", "gemini", "bard.google.com", "copilot", "copilot.microsoft.com",
		"deepseek", "chat.deepseek.com", "grok", "grok.com", "chat.mistral.ai", "mistral", "meta.ai", "kimi.com", "chat.qwen.ai", "poe.com", "you.com",
		"phind.com", "notebooklm.google.com", "doubao.com"}, nil},
	{"Newsletters", []string{"email", "mail", "e-mail", "substack", "beehiiv", "mail.google.com", "mail.yahoo.com", "com.google.android.gm",
		"mail.proton.me", "outlook.live.com", "outlook.office.com", "buttondown.com", "convertkit", "mailchimp", "tldr"},
		[]string{"newsletter", ".substack.com", ".beehiiv.com", "tldr", "mailchi.mp", "campaign-archive"}},
	{"Search", []string{"google", "bing", "duckduckgo", "ecosia", "kagi", "brave search", "yahoo", "baidu", "yandex", "startpage.com", "qwant.com",
		"naver.com", "seznam.cz", "swisscows.com", "mojeek.com", "lite.qwant.com", "marginalia-search.com", "search.marginalia.nu", "com.google.android.googlequicksearchbox"},
		[]string{"search.yahoo.", "yandex.", "baidu.com", "searx", ".naver.com"}},
	{"Social", []string{"linkedin", "x", "reddit", "facebook", "bluesky", "hacker news", "lobsters", "instagram", "l.instagram.com", "instagram.com",
		"threads", "threads.net", "threads.com", "l.threads.com", "youtube", "youtube.com", "m.youtube.com", "tiktok", "tiktok.com", "pinterest", "pinterest.com",
		"mastodon", "mastodon.social", "hachyderm.io", "fosstodon.org", "tildes.net", "news.ycombinator.com", "quora.com", "discord", "discord.com",
		"telegram", "t.me", "web.telegram.org", "org.telegram.messenger", "whatsapp", "web.whatsapp.com", "com.slack", "slack", "vk.com", "weibo.com", "xing.com"},
		[]string{"mastodon."}},
}

const (
	otherSites = "Other sites" // The source is an address.
	campaigns  = "Campaigns"   // It is a name from utm_source that no group knows.
)

// channelSQL turns the column source into its channel.
var channelSQL = func() string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var b strings.Builder
	b.WriteString("case when source = '' then ''")
	for _, c := range channels {
		var names []string
		for _, s := range c.sources {
			names = append(names, quote(s))
		}
		b.WriteString(" when lower(source) in (" + strings.Join(names, ", ") + ")")
		for _, p := range c.parts {
			b.WriteString(" or contains(lower(source), " + quote(p) + ")")
		}
		b.WriteString(" then " + quote(c.name))
	}
	b.WriteString(" when contains(source, '.') then " + quote(otherSites) + " else " + quote(campaigns) + " end")
	return b.String()
}()
