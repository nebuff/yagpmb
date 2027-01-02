package bot

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
)

func (b *Bot) registerStdCommands() {
	add := func(name, category, desc string, perms []string, run func(*Bot, *CmdCtx) error) {
		b.addCommand(&Command{Name: name, Category: category, Description: desc, Permissions: perms, Run: run})
	}
	add("eightball", "Fun", "Asks the magic 8-ball a yes or no question.", nil, (*Bot).cmd8Ball)
	add("roll", "Fun", "Rolls dice, like 1d6, 2d20 or 3d8.", nil, (*Bot).cmdRoll)
	add("calc", "Utility", "Calculates an arithmetic expression.", nil, (*Bot).cmdCalc)
	add("customembed", "Utility", "Sends a custom embed from a JSON object.", []string{"manageMessages", "manageCommunity"}, (*Bot).cmdCustomEmbed)
	add("simpleembed", "Utility", "Sends a simple embed with a title, text and colour.", []string{"manageMessages", "manageCommunity"}, (*Bot).cmdSimpleEmbed)
	add("createinvite", "Utility", "Creates an invite link for a channel.", []string{"createInvites", "manageCommunity", "manageChannels"}, (*Bot).cmdCreateInvite)
	add("invite", "Utility", "Shows the bot's info and how to add it to a community.", nil, (*Bot).cmdInvite)
	add("listroles", "Roles", "Lists all roles of the community.", nil, (*Bot).cmdListRoles)
	add("roleinfo", "Roles", "Shows details about a role.", nil, (*Bot).cmdRoleInfo)
	add("currenttime", "Utility", "Shows the current time in a timezone.", nil, (*Bot).cmdCurrentTime)
	add("setstatus", "Utility", "Sets the bot's status and activity text.", []string{"manageCommunity"}, (*Bot).cmdSetStatus)
	add("cleardm", "Utility", "Deletes a direct message sent by the bot (Mooted cannot list DMs).", nil, (*Bot).cmdClearDM)
	add("viewperms", "Utility", "Shows a member's permissions, optionally in one channel.", nil, (*Bot).cmdViewPerms)
	add("info", "Utility", "Shows information about the bot.", nil, (*Bot).cmdInfo)
	add("findserver", "Utility", "Searches communities the bot is installed in.", []string{"manageCommunity"}, (*Bot).cmdFindServer)
	add("topgames", "Fun", "Shows the most played games on Steam right now.", nil, (*Bot).cmdTopGames)
	add("catfact", "Fun", "Shows a random cat fact.", nil, (*Bot).cmdCatFact)
	add("dogfact", "Fun", "Shows a random dog fact.", nil, (*Bot).cmdDogFact)
	add("dadjoke", "Fun", "Shows a random dad joke.", nil, (*Bot).cmdDadJoke)
	add("advice", "Fun", "Shows a random piece of advice.", nil, (*Bot).cmdAdvice)
	add("inspire", "Fun", "Shows an inspiring quote.", nil, (*Bot).cmdInspire)
	add("roast", "Fun", "Shows a playful roast.", nil, (*Bot).cmdRoast)
	add("topic", "Fun", "Shows a random conversation topic.", nil, (*Bot).cmdTopic)
	add("throw", "Fun", "Throws a random object at someone.", nil, (*Bot).cmdThrow)
	add("wouldyourather", "Fun", "Shows a random Would You Rather question.", nil, (*Bot).cmdWouldYouRather)
	add("xkcd", "Fun", "Shows the latest or a chosen xkcd comic.", nil, (*Bot).cmdxkcd)
	add("forex", "Utility", "Converts currency using live exchange rates.", nil, (*Bot).cmdForex)
	add("weather", "Utility", "Shows the current weather for a place.", nil, (*Bot).cmdWeather)
	add("define", "Utility", "Looks up a word in a dictionary.", nil, (*Bot).cmdDefine)
	add("dictionary", "Utility", "Looks up a word in a dictionary (alias of /define).", nil, (*Bot).cmdDefine)
}

func pickRandom(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[rand.Intn(len(list))]
}

// ---------------------------------------------------------------------------
// Fun commands

var eightBallAnswers = []string{
	"It is certain.", "It is decidedly so.", "Without a doubt.", "Yes, definitely.",
	"You may rely on it.", "As I see it, yes.", "Most likely.", "Outlook good.",
	"Yes.", "Signs point to yes.", "Reply hazy, try again.", "Ask again later.",
	"Better not tell you now.", "Cannot predict now.", "Concentrate and ask again.",
	"Don't count on it.", "My reply is no.", "My sources say no.",
	"Outlook not so good.", "Very doubtful.",
}

func (b *Bot) cmd8Ball(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("eightball")+"`")
		return nil
	}
	q := strings.TrimSpace(strings.Join(c.Args, " "))
	b.reply(c, fmt.Sprintf("🎱 **Question:** %s\n**Answer:** %s", truncate(q, 300), pickRandom(eightBallAnswers)))
	return nil
}

type diceRoll struct {
	count int
	sides int
}

func parseDice(spec string) (diceRoll, error) {
	spec = strings.ToLower(strings.TrimSpace(spec))
	if spec == "" {
		spec = "1d6"
	}
	count := 1
	sides := 6
	if i := strings.Index(spec, "d"); i >= 0 {
		left, right := strings.TrimSpace(spec[:i]), strings.TrimSpace(spec[i+1:])
		if left != "" {
			n, err := strconv.Atoi(left)
			if err != nil || n < 1 || n > 20 {
				return diceRoll{}, fmt.Errorf("dice count must be 1 to 20")
			}
			count = n
		}
		n, err := strconv.Atoi(right)
		if err != nil || n < 2 || n > 1000 {
			return diceRoll{}, fmt.Errorf("dice sides must be 2 to 1000")
		}
		sides = n
	} else {
		n, err := strconv.Atoi(spec)
		if err != nil || n < 2 || n > 1000 {
			return diceRoll{}, fmt.Errorf("use NdM like 2d20, or a number of sides like 6")
		}
		sides = n
	}
	return diceRoll{count: count, sides: sides}, nil
}

func (b *Bot) cmdRoll(c *CmdCtx) error {
	spec := "1d6"
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		spec = c.Args[0]
	}
	d, err := parseDice(spec)
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	rolls := make([]int, d.count)
	total := 0
	for i := range rolls {
		rolls[i] = rand.Intn(d.sides) + 1
		total += rolls[i]
	}
	parts := make([]string, len(rolls))
	for i, r := range rolls {
		parts[i] = strconv.Itoa(r)
	}
	out := fmt.Sprintf("🎲 Rolled **%dd%d**: %s", d.count, d.sides, strings.Join(parts, ", "))
	if d.count > 1 {
		out += fmt.Sprintf(" · **Total: %d**", total)
	}
	b.reply(c, out)
	return nil
}

var roasts = []string{
	"You bring everyone so much joy — when you leave the room.",
	"You're not stupid; you just have bad luck thinking.",
	"Somewhere a tree is working hard to produce your oxygen. Apologize to it.",
	"You have the perfect face for radio.",
	"Your secrets are safe with me. I never even listen to you.",
	"If laziness were a sport, you would finish second — because you would not bother to win.",
	"You are proof that evolution can take a coffee break.",
	"Your Wi-Fi has more personality than you.",
}

var topics = []string{
	"If you could travel anywhere tomorrow, where would you go?",
	"What is a movie you can watch again and again?",
	"What is the best meal you have ever eaten?",
	"What skill would you like to learn this year?",
	"What is your favourite season and why?",
	"What is a small thing that always makes your day better?",
	"If you had a superpower, which one would you choose?",
	"What is the best piece of advice you have received?",
	"Which game or book has stuck with you the longest?",
	"What would your perfect weekend look like?",
}

var throwObjects = []string{
	"a snowball", "a pillow", "a tomato", "a rubber duck", "a water balloon", "a pancake",
	"a paper plane", "a marshmallow", "a beach ball", "a floppy fish", "a lemon", "a slipper",
}

var wouldYouRatherList = []string{
	"Would you rather fly or be invisible?",
	"Would you rather always be 10 minutes late or always be 20 minutes early?",
	"Would you rather have unlimited money or unlimited time?",
	"Would you rather live in space or under the sea?",
	"Would you rather never use social media again or never watch movies again?",
	"Would you rather speak every language or play every instrument?",
	"Would you rather have a pet dinosaur or a robot butler?",
	"Would you rather always have to sing instead of speak or dance everywhere you go?",
	"Would you rather explore the Amazon or the Moon?",
	"Would you rather have a rewind button or a pause button for your life?",
}

func (b *Bot) cmdRoast(c *CmdCtx) error {
	b.reply(c, "🔥 "+pickRandom(roasts))
	return nil
}

func (b *Bot) cmdTopic(c *CmdCtx) error {
	b.reply(c, "💬 "+pickRandom(topics))
	return nil
}

func (b *Bot) cmdWouldYouRather(c *CmdCtx) error {
	b.reply(c, "🤔 "+pickRandom(wouldYouRatherList))
	return nil
}

func (b *Bot) cmdThrow(c *CmdCtx) error {
	obj := pickRandom(throwObjects)
	if len(c.Args) > 0 && c.Args[0] != "" {
		idStr, ok := parseUserArg(c.Args[0])
		if !ok {
			b.reply(c, "❌ Give a member mention or ID.")
			return nil
		}
		b.reply(c, fmt.Sprintf("🤾 Threw %s at <@%s>!", obj, idStr))
		return nil
	}
	b.reply(c, fmt.Sprintf("🤾 Threw %s at the air!", obj))
	return nil
}

// ---------------------------------------------------------------------------
// Calculator

type calcParser struct {
	src string
	pos int
}

func (p *calcParser) skipSpace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *calcParser) parseExpr() (float64, error) {
	v, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return v, nil
		}
		op := p.src[p.pos]
		if op != '+' && op != '-' {
			return v, nil
		}
		p.pos++
		r, err := p.parseTerm()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			v += r
		} else {
			v -= r
		}
	}
}

func (p *calcParser) parseTerm() (float64, error) {
	v, err := p.parsePower()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return v, nil
		}
		op := p.src[p.pos]
		if op != '*' && op != '/' && op != '%' {
			return v, nil
		}
		p.pos++
		r, err := p.parsePower()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			v *= r
		case '/':
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= r
		case '%':
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v = math.Mod(v, r)
		}
	}
}

func (p *calcParser) parsePower() (float64, error) {
	v, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	p.skipSpace()
	if p.pos < len(p.src) && p.src[p.pos] == '^' {
		p.pos++
		r, err := p.parsePower()
		if err != nil {
			return 0, err
		}
		return math.Pow(v, r), nil
	}
	return v, nil
}

func (p *calcParser) parseUnary() (float64, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0, fmt.Errorf("unexpected end")
	}
	switch p.src[p.pos] {
	case '+':
		p.pos++
		return p.parseUnary()
	case '-':
		p.pos++
		v, err := p.parseUnary()
		return -v, err
	}
	return p.parsePrimary()
}

func (p *calcParser) parsePrimary() (float64, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0, fmt.Errorf("unexpected end")
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, fmt.Errorf("missing closing parenthesis")
		}
		p.pos++
		return v, nil
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		n, err := strconv.ParseFloat(p.src[start:p.pos], 64)
		if err != nil {
			return 0, fmt.Errorf("bad number")
		}
		return n, nil
	}
	// Named constants and simple functions.
	start := p.pos
	for p.pos < len(p.src) && ((p.src[p.pos] >= 'a' && p.src[p.pos] <= 'z') || (p.src[p.pos] >= 'A' && p.src[p.pos] <= 'Z')) {
		p.pos++
	}
	name := strings.ToLower(p.src[start:p.pos])
	switch name {
	case "pi":
		return math.Pi, nil
	case "e":
		return math.E, nil
	case "sqrt", "abs", "round", "floor", "ceil", "sin", "cos", "tan", "log", "ln":
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != '(' {
			return 0, fmt.Errorf("%s needs parentheses, like %s(9)", name, name)
		}
		p.pos++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, fmt.Errorf("missing closing parenthesis")
		}
		p.pos++
		switch name {
		case "sqrt":
			return math.Sqrt(v), nil
		case "abs":
			return math.Abs(v), nil
		case "round":
			return math.Round(v), nil
		case "floor":
			return math.Floor(v), nil
		case "ceil":
			return math.Ceil(v), nil
		case "sin":
			return math.Sin(v), nil
		case "cos":
			return math.Cos(v), nil
		case "tan":
			return math.Tan(v), nil
		case "log":
			return math.Log10(v), nil
		case "ln":
			return math.Log(v), nil
		}
	}
	if name == "" {
		return 0, fmt.Errorf("unexpected character %q", string(ch))
	}
	return 0, fmt.Errorf("unknown name %q", name)
}

func evalCalc(src string) (float64, error) {
	src = strings.TrimSpace(strings.ReplaceAll(src, ",", ""))
	if src == "" {
		return 0, fmt.Errorf("empty expression")
	}
	if len(src) > 500 {
		return 0, fmt.Errorf("expression is too long")
	}
	p := &calcParser{src: src}
	v, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	p.skipSpace()
	if p.pos != len(src) {
		return 0, fmt.Errorf("unexpected character %q", string(src[p.pos]))
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("result is not a finite number")
	}
	return v, nil
}

func (b *Bot) cmdCalc(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("calc")+"`")
		return nil
	}
	expr := strings.Join(c.Args, " ")
	v, err := evalCalc(expr)
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	b.reply(c, fmt.Sprintf("🧮 `%s` = **%s**", truncate(expr, 300), strconv.FormatFloat(v, 'g', 12, 64)))
	return nil
}

// ---------------------------------------------------------------------------
// Embeds and colours

var colorNames = map[string]int{
	"red": 0xed4245, "green": 0x57f287, "blue": 0x5865f2, "yellow": 0xfee75c,
	"orange": 0xe67e22, "purple": 0x9b59b6, "pink": 0xeb459e, "cyan": 0x1abc9c,
	"white": 0xffffff, "black": 0x000000, "blurple": 0x5865f2, "grey": 0x99aab5,
	"gray": 0x99aab5, "gold": 0xf1c40f, "teal": 0x1abc9c,
}

func parseColorValue(raw any) (int, bool) {
	switch v := raw.(type) {
	case float64:
		n := int(v)
		if n >= 0 && n <= 0xffffff {
			return n, true
		}
	case string:
		s := strings.ToLower(strings.TrimSpace(v))
		if s == "" {
			return 0, false
		}
		if c, ok := colorNames[s]; ok {
			return c, true
		}
		s = strings.TrimPrefix(s, "#")
		s = strings.TrimPrefix(s, "0x")
		if n, err := strconv.ParseInt(s, 16, 32); err == nil && n >= 0 && n <= 0xffffff {
			return int(n), true
		}
	}
	return 0, false
}

func parseColorArg(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return guiEmbedColor, true
	}
	if c, ok := colorNames[strings.ToLower(s)]; ok {
		return c, true
	}
	hex := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(s), "#"), "0x")
	if n, err := strconv.ParseInt(hex, 16, 32); err == nil && n >= 0 && n <= 0xffffff {
		return int(n), true
	}
	return 0, false
}

func parseEmbedMap(m map[string]any) (mooted.Embed, error) {
	var e mooted.Embed
	str := func(key string) string {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	e.Title = truncate(str("title"), 256)
	e.Description = truncate(str("description"), 4096)
	e.URL = strings.TrimSpace(str("url"))
	if v, ok := m["color"]; ok {
		if c, ok := parseColorValue(v); ok {
			e.Color = mooted.Ptr(c)
		} else {
			return e, fmt.Errorf("color must be a number, a hex string or a colour name")
		}
	} else {
		e.Color = mooted.Ptr(guiEmbedColor)
	}
	if raw, ok := m["fields"].([]any); ok {
		for i, item := range raw {
			if i >= 25 {
				break
			}
			fm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			getS := func(k string) string {
				s, _ := fm[k].(string)
				return s
			}
			if strings.TrimSpace(getS("name")) == "" || strings.TrimSpace(getS("value")) == "" {
				continue
			}
			e.Fields = append(e.Fields, mooted.EmbedField{
				Name:   truncate(getS("name"), 256),
				Value:  truncate(getS("value"), 1024),
				Inline: fm["inline"] == true,
			})
		}
	}
	if raw, ok := m["author"]; ok {
		switch a := raw.(type) {
		case string:
			if strings.TrimSpace(a) != "" {
				e.Author = &mooted.EmbedAuthor{Name: truncate(a, 256)}
			}
		case map[string]any:
			name, _ := a["name"].(string)
			if strings.TrimSpace(name) != "" {
				u, _ := a["url"].(string)
				icon, _ := a["icon_url"].(string)
				if icon == "" {
					icon, _ = a["iconURL"].(string)
				}
				e.Author = &mooted.EmbedAuthor{Name: truncate(name, 256), URL: u, IconURL: icon}
			}
		}
	}
	if raw, ok := m["footer"]; ok {
		switch f := raw.(type) {
		case string:
			if strings.TrimSpace(f) != "" {
				e.Footer = &mooted.EmbedFooter{Text: truncate(f, 2048)}
			}
		case map[string]any:
			text, _ := f["text"].(string)
			if strings.TrimSpace(text) != "" {
				icon, _ := f["icon_url"].(string)
				if icon == "" {
					icon, _ = f["iconURL"].(string)
				}
				e.Footer = &mooted.EmbedFooter{Text: truncate(text, 2048), IconURL: icon}
			}
		}
	}
	parseImage := func(raw any) *mooted.EmbedImage {
		switch v := raw.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return &mooted.EmbedImage{URL: v}
			}
		case map[string]any:
			u, _ := v["url"].(string)
			if strings.TrimSpace(u) != "" {
				return &mooted.EmbedImage{URL: u}
			}
		}
		return nil
	}
	if v, ok := m["image"]; ok {
		e.Image = parseImage(v)
	}
	if v, ok := m["thumbnail"]; ok {
		e.Thumbnail = parseImage(v)
	}
	if v, ok := m["timestamp"]; ok {
		_ = v
	}
	return e, nil
}

func (b *Bot) cmdCustomEmbed(c *CmdCtx) error {
	// Slash args: customembed, json, channel
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("customembed")+"`")
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(c.Args[1]), &m); err != nil {
		b.reply(c, "❌ Invalid JSON: "+truncate(err.Error(), 300))
		return nil
	}
	embed, err := parseEmbedMap(m)
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	if embed.Title == "" && embed.Description == "" && len(embed.Fields) == 0 && embed.Image == nil && embed.Author == nil {
		b.reply(c, "❌ The embed needs a title, description, fields, image or author.")
		return nil
	}
	channelID := c.ChannelID
	if len(c.Args) > 2 && c.Args[2] != "" && c.Args[2] != "-" {
		ch, err := b.findTextChannel(c.CommunityID, c.Args[2])
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	if err := b.sendEmbed(channelID, embed); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Embed sent to %s.", mentionChannel(channelID)))
	return nil
}

func (b *Bot) cmdSimpleEmbed(c *CmdCtx) error {
	// Slash args: simpleembed, text, title, color, channel
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("simpleembed")+"`")
		return nil
	}
	text := strings.TrimSpace(c.Args[1])
	if text == "" {
		b.reply(c, "❌ Give the embed text.")
		return nil
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	title := get(2)
	if title == "-" {
		title = ""
	}
	colorStr := get(3)
	if colorStr == "-" {
		colorStr = ""
	}
	color, ok := parseColorArg(colorStr)
	if !ok {
		b.reply(c, "❌ Colour must be a hex value like #5865f2 or a name like red, blue or green.")
		return nil
	}
	channelID := c.ChannelID
	if v := get(4); v != "" && v != "-" {
		ch, err := b.findTextChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	embed := mooted.Embed{
		Title:       truncate(title, 256),
		Description: truncate(text, 4096),
		Color:       mooted.Ptr(color),
	}
	if embed.Title == "" {
		embed.Title = ""
	}
	if err := b.sendEmbed(channelID, embed); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Embed sent to %s.", mentionChannel(channelID)))
	return nil
}

// ---------------------------------------------------------------------------
// Invites, roles, info, permissions

func (b *Bot) cmdCreateInvite(c *CmdCtx) error {
	// Slash args: createinvite, channel, max_uses, expires_in
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	channelID := c.ChannelID
	if v := get(1); v != "" && v != "-" {
		ch, err := b.findTextChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	maxUses := 0
	if v := get(2); v != "" && v != "-" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			b.reply(c, "❌ max_uses must be a number from 0 to 100 (0 means unlimited).")
			return nil
		}
		maxUses = n
	}
	var expires *int
	expiresArg := get(3)
	if expiresArg != "" && expiresArg != "-" {
		if expiresArg == "never" || expiresArg == "0" || expiresArg == "off" {
			expires = mooted.Ptr(0)
		} else {
			d, err := parseDuration(expiresArg)
			if err != nil || d < time.Second {
				b.reply(c, "❌ expires_in must be a duration like 1h, 1d, 7d, or `never`.")
				return nil
			}
			if d > 30*24*time.Hour {
				b.reply(c, "❌ Invites can last at most 30 days.")
				return nil
			}
			secs := int(d / time.Second)
			expires = &secs
		}
	}
	inv, err := b.api.CreateInvite(b.ctx(), c.CommunityID, mooted.CreateInviteOptions{
		ChannelID: channelID,
		MaxUses:   maxUses,
		ExpiresIn: expires,
	})
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Invite created for %s: https://mooted.app/invite/%s\nUses: %d · Max uses: %s", mentionChannel(channelID), inv.Code, inv.Uses, maxUsesLabel(inv.MaxUses)))
	return nil
}

func maxUsesLabel(n int) string {
	if n <= 0 {
		return "unlimited"
	}
	return strconv.Itoa(n)
}

func (b *Bot) cmdInvite(c *CmdCtx) error {
	var sb strings.Builder
	sb.WriteString("**YAGPMB** — a YAGPDB-style bot for Mooted.\n")
	if b.me != nil {
		fmt.Fprintf(&sb, "**Bot:** %s (`%s`)\n", b.me.Name(), b.me.Username)
		fmt.Fprintf(&sb, "**ID:** %d", b.me.ID)
		if b.me.PublicID != "" {
			fmt.Fprintf(&sb, " · **Public ID:** %s", b.me.PublicID)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("Use the Mooted app directory to add the bot to a community. Run `/gui` in a community for the control panel.")
	b.reply(c, sb.String())
	return nil
}

func (b *Bot) cmdListRoles(c *CmdCtx) error {
	roles, err := b.cache.Roles(b.ctx(), c.CommunityID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	if len(roles) == 0 {
		b.reply(c, "This community has no roles.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Roles** (%d)\n", len(roles))
	for _, r := range roles {
		line := fmt.Sprintf("• **%s** — ID `%d`", truncate(r.Name, 100), r.ID)
		if r.Everyone {
			line += " (@everyone)"
		}
		if r.Hoist {
			line += " · hoisted"
		}
		if r.Mentionable {
			line += " · mentionable"
		}
		if r.Color != "" {
			line += " · #" + strings.TrimPrefix(r.Color, "#")
		}
		sb.WriteString(line + "\n")
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdRoleInfo(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("roleinfo")+"`")
		return nil
	}
	role, err := b.resolveRole(c.CommunityID, c.Args)
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Role: %s**\n", role.Name)
	fmt.Fprintf(&sb, "**ID:** %d\n", role.ID)
	if role.Color != "" {
		fmt.Fprintf(&sb, "**Colour:** %s\n", role.Color)
	}
	fmt.Fprintf(&sb, "**Position:** %d\n", role.Position)
	fmt.Fprintf(&sb, "**Mentionable:** %v · **Hoisted:** %v · **Managed:** %v\n", role.Mentionable, role.Hoist, role.Managed)
	if role.Everyone {
		sb.WriteString("**Everyone role:** yes\n")
	}
	var allowed []string
	for perm, ok := range role.Permissions {
		if ok {
			allowed = append(allowed, perm)
		}
	}
	sortStrings(allowed)
	if len(allowed) == 0 {
		sb.WriteString("**Permissions:** none")
	} else {
		fmt.Fprintf(&sb, "**Permissions (%d):** %s", len(allowed), truncate(strings.Join(allowed, ", "), 1500))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func sortStrings(s []string) {
	for i := 0; i < len(s); i++ {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

func (b *Bot) cmdCurrentTime(c *CmdCtx) error {
	tz := "UTC"
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		tz = strings.TrimSpace(c.Args[0])
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		b.reply(c, "❌ Unknown timezone `"+tz+"`. Use an IANA name like `Europe/London`, `America/New_York` or `UTC`.")
		return nil
	}
	now := time.Now().In(loc)
	b.reply(c, fmt.Sprintf("🕒 **%s** — %s (%s)", tz, now.Format("2006-01-02 15:04:05 MST"), now.Format("Monday, 2 January 2006")))
	return nil
}

func (b *Bot) cmdSetStatus(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("setstatus")+"`")
		return nil
	}
	statusArg := strings.ToLower(strings.TrimSpace(c.Args[0]))
	var status mooted.PresenceStatus
	switch statusArg {
	case "online":
		status = mooted.PresenceOnline
	case "idle":
		status = mooted.PresenceIdle
	case "dnd":
		status = mooted.PresenceDND
	case "invisible":
		status = mooted.PresenceInvisible
	default:
		b.reply(c, "❌ Status must be online, idle, dnd or invisible.")
		return nil
	}
	activity := ""
	if len(c.Args) > 1 && c.Args[1] != "-" && c.Args[1] != "" {
		activity = truncate(strings.TrimSpace(strings.Join(c.Args[1:], " ")), 128)
	}
	if err := b.api.SetPresence(b.ctx(), status, activity); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	out := fmt.Sprintf("✅ Bot status set to **%s**.", statusArg)
	if activity != "" {
		out += " Activity: " + activity
	}
	b.reply(c, out)
	return nil
}

func (b *Bot) cmdClearDM(c *CmdCtx) error {
	// Slash args: cleardm, user, message_id
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	userArg := get(1)
	msgArg := get(2)
	if msgArg == "" || msgArg == "-" {
		b.reply(c, "Mooted has no endpoint to list the bot's DMs, so `/cleardm` needs the message ID to delete.\nUse `/cleardm user:<@user> message_id:<id>`, or delete the message from the DM.")
		return nil
	}
	msgID, err := strconv.ParseInt(msgArg, 10, 64)
	if err != nil || msgID < 1 {
		b.reply(c, "❌ Message ID must be a number.")
		return nil
	}
	uid := c.Author.ID
	if userArg != "" && userArg != "-" {
		idStr, ok := parseUserArg(userArg)
		if !ok {
			b.reply(c, "❌ Give a user mention or user ID.")
			return nil
		}
		uid, _ = strconv.ParseInt(idStr, 10, 64)
	}
	if err := b.api.DeleteDM(b.ctx(), int64String(uid), msgID); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Deleted DM message `%d` for %s.", msgID, mentionUser(uid)))
	return nil
}

func (b *Bot) cmdViewPerms(c *CmdCtx) error {
	// Slash args: viewperms, user, channel
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	userArg := get(1)
	target := mentionUser(c.Author.ID)
	if userArg != "" && userArg != "-" {
		target = userArg
	}
	m, ok := b.requireMember(c, target)
	if !ok {
		return nil
	}
	perms := append([]string(nil), m.Permissions...)
	sortStrings(perms)
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Permissions for %s**\n", mentionUser(m.ID))
	if m.Owner {
		sb.WriteString("**Owner:** yes (has every permission)\n")
	}
	if len(perms) == 0 {
		sb.WriteString("**Community permissions:** none\n")
	} else {
		fmt.Fprintf(&sb, "**Community permissions:** %s\n", truncate(strings.Join(perms, ", "), 1800))
	}
	if chArg := get(2); chArg != "" && chArg != "-" {
		ch, err := b.findChannel(c.CommunityID, chArg)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		fmt.Fprintf(&sb, "\n**Channel:** %s\n", mentionChannel(ch.ID))
		found := false
		for _, ow := range ch.PermissionOverwrites {
			if ow.Type == "member" && ow.ID == m.ID {
				found = true
				fmt.Fprintf(&sb, "**Member overwrite allow:** %s\n**Member overwrite deny:** %s\n", truncate(strings.Join(ow.Allow, ", "), 700), truncate(strings.Join(ow.Deny, ", "), 700))
			}
		}
		if !found {
			sb.WriteString("No direct member overwrite on this channel.\n")
		}
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdInfo(c *CmdCtx) error {
	var sb strings.Builder
	sb.WriteString("**YAGPMB** — YAGPDB features for Mooted.\n")
	if b.me != nil {
		fmt.Fprintf(&sb, "**Bot:** %s (`%s`) · ID `%d`\n", b.me.Name(), b.me.Username, b.me.ID)
	}
	fmt.Fprintf(&sb, "**Uptime:** %s\n", formatDuration(time.Since(b.started).Round(time.Second)))
	fmt.Fprintf(&sb, "**Commands:** %d\n", len(b.commands))
	sb.WriteString("**Features:** moderation, logging, autoroles, reaction roles, giveaways, automod, custom commands, reminders, reputation, polls, community events, tickets, verification, voice roles, server stats, feeds, trivia, utility and fun commands, and the `/gui` control panel.")
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdFindServer(c *CmdCtx) error {
	query := strings.ToLower(strings.TrimSpace(strings.Join(c.Args, " ")))
	comms, err := b.api.ListCommunities(b.ctx())
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	var sb strings.Builder
	count := 0
	for _, comm := range comms {
		if query != "" && !strings.Contains(strings.ToLower(comm.Name), query) && !strings.Contains(int64String(comm.CommunityID), query) {
			continue
		}
		fmt.Fprintf(&sb, "• **%s** — ID `%d`\n", truncate(comm.Name, 100), comm.CommunityID)
		count++
		if count >= 50 {
			break
		}
	}
	if count == 0 {
		b.reply(c, "No installed community matches that search.")
		return nil
	}
	b.reply(c, truncate(fmt.Sprintf("**Installed communities** (%d)\n%s", count, sb.String()), 4000))
	return nil
}

// ---------------------------------------------------------------------------
// External lookups

func (b *Bot) fetchJSON(rawURL string, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(b.ctx(), http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "YAGPMB/1.0")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := b.httpClient
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("service returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("could not read the service answer: %w", err)
	}
	return nil
}

func (b *Bot) cmdCatFact(c *CmdCtx) error {
	var out struct {
		Fact string `json:"fact"`
	}
	if err := b.fetchJSON("https://catfact.ninja/fact", nil, &out); err != nil || out.Fact == "" {
		b.reply(c, "❌ Could not get a cat fact right now.")
		return nil
	}
	b.reply(c, "🐱 "+truncate(out.Fact, 1000))
	return nil
}

func (b *Bot) cmdDogFact(c *CmdCtx) error {
	var out struct {
		Facts []string `json:"facts"`
	}
	if err := b.fetchJSON("https://dog-api.kinduff.com/api/facts", nil, &out); err != nil || len(out.Facts) == 0 {
		b.reply(c, "❌ Could not get a dog fact right now.")
		return nil
	}
	b.reply(c, "🐶 "+truncate(out.Facts[0], 1000))
	return nil
}

func (b *Bot) cmdDadJoke(c *CmdCtx) error {
	var out struct {
		Joke string `json:"joke"`
	}
	if err := b.fetchJSON("https://icanhazdadjoke.com/", map[string]string{"Accept": "application/json"}, &out); err != nil || out.Joke == "" {
		b.reply(c, "❌ Could not get a dad joke right now.")
		return nil
	}
	b.reply(c, "😂 "+truncate(out.Joke, 1000))
	return nil
}

func (b *Bot) cmdAdvice(c *CmdCtx) error {
	var out struct {
		Slip struct {
			Advice string `json:"advice"`
		} `json:"slip"`
	}
	if err := b.fetchJSON("https://api.adviceslip.com/advice", nil, &out); err != nil || out.Slip.Advice == "" {
		b.reply(c, "❌ Could not get advice right now.")
		return nil
	}
	b.reply(c, "💡 "+truncate(out.Slip.Advice, 1000))
	return nil
}

func (b *Bot) cmdInspire(c *CmdCtx) error {
	var out []struct {
		Q string `json:"q"`
		A string `json:"a"`
	}
	if err := b.fetchJSON("https://zenquotes.io/api/random", nil, &out); err != nil || len(out) == 0 || out[0].Q == "" {
		b.reply(c, "❌ Could not get a quote right now.")
		return nil
	}
	text := fmt.Sprintf("✨ *%s*", truncate(out[0].Q, 900))
	if out[0].A != "" {
		text += "\n— " + truncate(out[0].A, 100)
	}
	b.reply(c, text)
	return nil
}

func (b *Bot) cmdxkcd(c *CmdCtx) error {
	num := 0
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(c.Args[0]))
		if err != nil || n < 1 {
			b.reply(c, "❌ Comic number must be a positive number.")
			return nil
		}
		num = n
	}
	u := "https://xkcd.com/info.0.json"
	if num > 0 {
		u = fmt.Sprintf("https://xkcd.com/%d/info.0.json", num)
	}
	var comic struct {
		Num   int    `json:"num"`
		Title string `json:"title"`
		Alt   string `json:"alt"`
		Img   string `json:"img"`
	}
	if err := b.fetchJSON(u, nil, &comic); err != nil || comic.Img == "" {
		b.reply(c, "❌ Could not load that xkcd comic.")
		return nil
	}
	b.replyEmbed(c, mooted.Embed{
		Title:       fmt.Sprintf("xkcd #%d — %s", comic.Num, truncate(comic.Title, 240)),
		URL:         fmt.Sprintf("https://xkcd.com/%d/", comic.Num),
		Description: truncate(comic.Alt, 2000),
		Color:       mooted.Ptr(guiEmbedColor),
		Image:       &mooted.EmbedImage{URL: comic.Img},
		Footer:      &mooted.EmbedFooter{Text: "xkcd.com"},
	})
	return nil
}

func (b *Bot) cmdForex(c *CmdCtx) error {
	// Slash args: forex, from, to, amount
	if len(c.Args) < 3 {
		b.reply(c, "Usage: `"+slashUsageFor("forex")+"`")
		return nil
	}
	from := strings.ToUpper(strings.TrimSpace(c.Args[1]))
	to := strings.ToUpper(strings.TrimSpace(c.Args[2]))
	if len(from) != 3 || len(to) != 3 {
		b.reply(c, "❌ Use three-letter currency codes like USD and EUR.")
		return nil
	}
	amount := 1.0
	if len(c.Args) > 3 && strings.TrimSpace(c.Args[3]) != "" && c.Args[3] != "-" {
		if v, err := strconv.ParseFloat(strings.TrimSpace(c.Args[3]), 64); err == nil && v > 0 {
			amount = v
		}
	}
	if from == to {
		b.reply(c, fmt.Sprintf("💱 %g %s = %g %s", amount, from, amount, to))
		return nil
	}
	u := "https://api.frankfurter.app/latest?from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to)
	var out struct {
		Base  string             `json:"base"`
		Date  string             `json:"date"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := b.fetchJSON(u, nil, &out); err != nil {
		b.reply(c, "❌ Could not get exchange rates: "+truncate(err.Error(), 200))
		return nil
	}
	rate, ok := out.Rates[to]
	if !ok {
		b.reply(c, fmt.Sprintf("❌ Could not convert %s to %s. Check the currency codes.", from, to))
		return nil
	}
	b.reply(c, fmt.Sprintf("💱 %g %s = **%.4f %s** (rate: 1 %s = %.6g %s, %s)", amount, from, amount*rate, to, from, rate, to, out.Date))
	return nil
}

var weatherDescriptions = map[int]string{
	0: "Clear sky", 1: "Mainly clear", 2: "Partly cloudy", 3: "Overcast",
	45: "Fog", 48: "Depositing rime fog", 51: "Light drizzle", 53: "Moderate drizzle",
	55: "Dense drizzle", 56: "Light freezing drizzle", 57: "Dense freezing drizzle",
	61: "Slight rain", 63: "Moderate rain", 65: "Heavy rain", 66: "Light freezing rain",
	67: "Heavy freezing rain", 71: "Slight snow", 73: "Moderate snow", 75: "Heavy snow",
	77: "Snow grains", 80: "Slight rain showers", 81: "Moderate rain showers",
	82: "Violent rain showers", 85: "Slight snow showers", 86: "Heavy snow showers",
	95: "Thunderstorm", 96: "Thunderstorm with slight hail", 99: "Thunderstorm with heavy hail",
}

func (b *Bot) cmdWeather(c *CmdCtx) error {
	if len(c.Args) < 1 || strings.TrimSpace(strings.Join(c.Args, " ")) == "" {
		b.reply(c, "Usage: `"+slashUsageFor("weather")+"`")
		return nil
	}
	place := strings.TrimSpace(strings.Join(c.Args, " "))
	var geo struct {
		Results []struct {
			Name      string  `json:"name"`
			Country   string  `json:"country"`
			Admin1    string  `json:"admin1"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	geoURL := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(place) + "&count=1&language=en&format=json"
	if err := b.fetchJSON(geoURL, nil, &geo); err != nil || len(geo.Results) == 0 {
		b.reply(c, "❌ Could not find that place.")
		return nil
	}
	loc := geo.Results[0]
	var wx struct {
		Current struct {
			Temperature         float64 `json:"temperature_2m"`
			ApparentTemperature float64 `json:"apparent_temperature"`
			Humidity            float64 `json:"relative_humidity_2m"`
			WeatherCode         int     `json:"weather_code"`
			WindSpeed           float64 `json:"wind_speed_10m"`
		} `json:"current"`
		CurrentUnits struct {
			Temperature         string `json:"temperature_2m"`
			ApparentTemperature string `json:"apparent_temperature"`
			Humidity            string `json:"relative_humidity_2m"`
			WindSpeed           string `json:"wind_speed_10m"`
		} `json:"current_units"`
	}
	wxURL := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%f&longitude=%f&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m", loc.Latitude, loc.Longitude)
	if err := b.fetchJSON(wxURL, nil, &wx); err != nil {
		b.reply(c, "❌ Could not get the weather: "+truncate(err.Error(), 200))
		return nil
	}
	desc := weatherDescriptions[wx.Current.WeatherCode]
	if desc == "" {
		desc = "Weather code " + strconv.Itoa(wx.Current.WeatherCode)
	}
	where := loc.Name
	if loc.Admin1 != "" {
		where += ", " + loc.Admin1
	}
	if loc.Country != "" {
		where += ", " + loc.Country
	}
	unit := wx.CurrentUnits.Temperature
	if unit == "" {
		unit = "°C"
	}
	windUnit := wx.CurrentUnits.WindSpeed
	if windUnit == "" {
		windUnit = "km/h"
	}
	b.reply(c, fmt.Sprintf("🌤 **Weather in %s**\n**%s** · %s%.1f%s (feels like %.1f%s)\n**Humidity:** %.0f%% · **Wind:** %.1f %s", where, desc, "", wx.Current.Temperature, unit, wx.Current.ApparentTemperature, unit, wx.Current.Humidity, wx.Current.WindSpeed, windUnit))
	return nil
}

func (b *Bot) cmdDefine(c *CmdCtx) error {
	if len(c.Args) < 1 || strings.TrimSpace(c.Args[0]) == "" {
		b.reply(c, "Usage: `"+slashUsageFor("define")+"`")
		return nil
	}
	word := strings.TrimSpace(c.Args[0])
	var entries []struct {
		Word     string `json:"word"`
		Phonetic string `json:"phonetic"`
		Meanings []struct {
			PartOfSpeech string `json:"partOfSpeech"`
			Definitions  []struct {
				Definition string `json:"definition"`
				Example    string `json:"example"`
			} `json:"definitions"`
		} `json:"meanings"`
	}
	u := "https://api.dictionaryapi.dev/api/v2/entries/en/" + url.PathEscape(word)
	if err := b.fetchJSON(u, nil, &entries); err != nil || len(entries) == 0 {
		b.reply(c, fmt.Sprintf("❌ No definition found for `%s`.", truncate(word, 60)))
		return nil
	}
	entry := entries[0]
	var sb strings.Builder
	fmt.Fprintf(&sb, "**%s**", entry.Word)
	if entry.Phonetic != "" {
		fmt.Fprintf(&sb, " /%s/", strings.Trim(entry.Phonetic, "/"))
	}
	sb.WriteString("\n")
	count := 0
	for _, m := range entry.Meanings {
		for i, d := range m.Definitions {
			if i >= 2 || count >= 6 {
				break
			}
			fmt.Fprintf(&sb, "\n*%s* — %s", m.PartOfSpeech, truncate(d.Definition, 400))
			if d.Example != "" {
				fmt.Fprintf(&sb, "\n_Example: %s_", truncate(d.Example, 200))
			}
			count++
		}
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdTopGames(c *CmdCtx) error {
	count := 5
	if len(c.Args) > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(c.Args[0])); err == nil && n > 0 {
			count = n
		}
	}
	if count > 10 {
		count = 10
	}
	var charts struct {
		Response struct {
			Ranks []struct {
				Rank             int   `json:"rank"`
				AppID            int64 `json:"appid"`
				ConcurrentInGame int64 `json:"concurrent_in_game"`
				PeakInGame       int64 `json:"peak_in_game"`
			} `json:"ranks"`
		} `json:"response"`
	}
	if err := b.fetchJSON("https://api.steampowered.com/ISteamChartsService/GetMostPlayedGames/v1/", nil, &charts); err != nil || len(charts.Response.Ranks) == 0 {
		b.reply(c, "❌ Could not get the Steam charts right now.")
		return nil
	}
	if count > len(charts.Response.Ranks) {
		count = len(charts.Response.Ranks)
	}
	var sb strings.Builder
	sb.WriteString("🎮 **Most played games on Steam right now**\n")
	for i := 0; i < count; i++ {
		r := charts.Response.Ranks[i]
		name := b.steamGameName(r.AppID)
		fmt.Fprintf(&sb, "`#%d` **%s** — %d playing (peak %d)\n", r.Rank, truncate(name, 80), r.ConcurrentInGame, r.PeakInGame)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) steamGameName(appID int64) string {
	u := fmt.Sprintf("https://store.steampowered.com/api/appdetails?appids=%d&filters=basic", appID)
	var out map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := b.fetchJSON(u, nil, &out); err != nil {
		return fmt.Sprintf("App %d", appID)
	}
	key := int64String(appID)
	if entry, ok := out[key]; ok && entry.Success && entry.Data.Name != "" {
		return entry.Data.Name
	}
	return fmt.Sprintf("App %d", appID)
}
