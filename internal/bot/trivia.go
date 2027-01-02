package bot

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

type triviaQuestion struct {
	Question string
	Answer   string
	Accept   []string
}

type triviaSession struct {
	CommunityID int64
	ChannelID   int64
	Questions   []triviaQuestion
	Index       int
	Total       int
	Seconds     int
	Answered    bool
	Timer       *time.Timer
	Scores      map[int64]int
	Names       map[int64]string
}

var triviaBank = []triviaQuestion{
	{"What is the capital of France?", "Paris", nil},
	{"What planet is known as the Red Planet?", "Mars", nil},
	{"How many legs does a spider have?", "8", []string{"eight"}},
	{"What is the largest ocean on Earth?", "Pacific Ocean", []string{"pacific"}},
	{"Who wrote the play Romeo and Juliet?", "William Shakespeare", []string{"shakespeare"}},
	{"What is the chemical symbol for water?", "H2O", []string{"h2o"}},
	{"How many days are in a leap year?", "366", []string{"366 days"}},
	{"What is the fastest land animal?", "Cheetah", nil},
	{"Which country is home to the kangaroo?", "Australia", nil},
	{"What is the boiling point of water in Celsius at sea level?", "100", []string{"100 c", "100 degrees"}},
	{"Who painted the Mona Lisa?", "Leonardo da Vinci", []string{"da vinci", "leonardo"}},
	{"What is the largest mammal?", "Blue whale", nil},
	{"How many continents are there?", "7", []string{"seven"}},
	{"What gas do plants absorb from the air?", "Carbon dioxide", []string{"co2"}},
	{"What is the square root of 144?", "12", []string{"twelve"}},
	{"In which year did World War II end?", "1945", nil},
	{"What language has the most native speakers?", "Mandarin Chinese", []string{"mandarin", "chinese"}},
	{"What is the hardest natural substance?", "Diamond", nil},
	{"How many players are on a soccer team on the field?", "11", []string{"eleven"}},
	{"What is the smallest planet in our solar system?", "Mercury", nil},
	{"Who invented the light bulb?", "Thomas Edison", []string{"edison"}},
	{"What is the currency of Japan?", "Yen", []string{"japanese yen"}},
	{"What organ pumps blood through the body?", "Heart", nil},
	{"How many bones are in the adult human body?", "206", nil},
	{"What is the capital of Japan?", "Tokyo", nil},
	{"What is 9 multiplied by 7?", "63", []string{"sixty three", "sixty-three"}},
	{"Which planet has the most moons?", "Saturn", nil},
	{"What is the freezing point of water in Fahrenheit?", "32", []string{"32 f"}},
	{"Who was the first person to walk on the Moon?", "Neil Armstrong", []string{"armstrong"}},
	{"What is the main ingredient in guacamole?", "Avocado", nil},
	{"What device measures temperature?", "Thermometer", nil},
	{"What is the largest country by land area?", "Russia", nil},
	{"Which animal is known as the king of the jungle?", "Lion", nil},
	{"What is the plural of mouse?", "Mice", nil},
	{"What is the capital of Italy?", "Rome", nil},
	{"How many minutes are in a full day?", "1440", []string{"1,440"}},
	{"What is the chemical symbol for gold?", "Au", nil},
	{"What is the tallest mountain in the world?", "Mount Everest", []string{"everest"}},
	{"Who developed the theory of relativity?", "Albert Einstein", []string{"einstein"}},
	{"What is the largest desert in the world?", "Antarctic Desert", []string{"antarctica", "antarctic"}},
	{"What is the speed of light in a vacuum, in km/s (rounded)?", "300000", []string{"300,000", "299792"}},
	{"Which instrument has 88 keys?", "Piano", nil},
	{"What is the capital of Canada?", "Ottawa", nil},
	{"How many hearts does an octopus have?", "3", []string{"three"}},
	{"What is the main gas in Earth's atmosphere?", "Nitrogen", nil},
	{"Which sea creature has eight arms?", "Octopus", nil},
	{"What is the longest river in the world?", "Nile", []string{"nile river", "amazon"}},
	{"What is the capital of Brazil?", "Brasilia", nil},
	{"How many sides does a hexagon have?", "6", []string{"six"}},
	{"What is the study of living things called?", "Biology", nil},
	{"Who is the author of Harry Potter?", "J.K. Rowling", []string{"jk rowling", "rowling"}},
	{"What is the largest internal organ in the human body?", "Liver", nil},
	{"What is the name of the galaxy we live in?", "Milky Way", []string{"milky way galaxy"}},
	{"What is the capital of Germany?", "Berlin", nil},
	{"How many letters are in the English alphabet?", "26", []string{"twenty six", "twenty-six"}},
	{"What is the chemical symbol for table salt?", "NaCl", nil},
	{"What is the tallest animal in the world?", "Giraffe", nil},
	{"What is the currency of the United Kingdom?", "Pound sterling", []string{"pound", "gbp"}},
	{"How many seconds are in an hour?", "3600", []string{"3,600"}},
	{"What planet is closest to the Sun?", "Mercury", nil},
	{"Who painted the Starry Night?", "Vincent van Gogh", []string{"van gogh", "vangogh"}},
	{"What is the largest bird in the world?", "Ostrich", nil},
	{"What is 15% of 200?", "30", []string{"thirty"}},
	{"What is the capital of Spain?", "Madrid", nil},
	{"What is the most spoken language in the world by total speakers?", "English", nil},
	{"Which vitamin is produced by the skin in sunlight?", "Vitamin D", []string{"vitamin d", "d"}},
}

func (b *Bot) registerTrivia() {
	b.addCommand(&Command{
		Name: "trivia", Category: "Trivia",
		Description: "Starts a trivia game in this channel, shows the leaderboard and ranks.",
		Run:         (*Bot).cmdTrivia,
	})
}

func (b *Bot) cmdTrivia(c *CmdCtx) error {
	sub := "start"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "start", "play":
		return b.triviaStartCmd(c)
	case "stop", "end":
		if b.stopTrivia(c.ChannelID) {
			b.reply(c, "🛑 Trivia stopped in this channel.")
		} else {
			b.reply(c, "There is no trivia game in this channel.")
		}
		return nil
	case "leaderboard", "top", "lb", "list":
		return b.triviaLeaderboardCmd(c)
	case "rank", "score":
		return b.triviaRankCmd(c)
	case "reset":
		ok, err := b.hasPermission(c.CommunityID, c.Author.ID, "manageCommunity", "manageMessages")
		if err != nil || !ok {
			b.reply(c, "❌ You don't have permission to reset the trivia leaderboard.")
			return nil
		}
		if err := b.db.ResetTriviaScores(c.CommunityID); err != nil {
			return err
		}
		b.reply(c, "✅ Trivia leaderboard reset.")
		return nil
	case "help":
		b.reply(c, "**Trivia**\n`/trivia start [questions:<1-50>] [seconds:<10-120>]` — starts a game in this channel\n`/trivia stop` — stops the game\n`/trivia leaderboard [count:<n>]` — top players\n`/trivia rank [user:<@user>]` — one player's score\n`/trivia reset` — clears the leaderboard\nType your answer in chat. The first correct answer wins the point.")
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `start`, `stop`, `leaderboard`, `rank`, `reset` or `help`.")
		return nil
	}
}

func (b *Bot) triviaStartCmd(c *CmdCtx) error {
	count := 5
	if len(c.Args) > 1 && strings.TrimSpace(c.Args[1]) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(c.Args[1]))
		if err != nil || n < 1 || n > 50 {
			b.reply(c, "❌ Questions must be a number from 1 to 50.")
			return nil
		}
		count = n
	}
	seconds := 20
	if len(c.Args) > 2 && strings.TrimSpace(c.Args[2]) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(c.Args[2]))
		if err != nil || n < 10 || n > 120 {
			b.reply(c, "❌ Seconds must be a number from 10 to 120.")
			return nil
		}
		seconds = n
	}
	b.triviaMu.Lock()
	if _, exists := b.triviaSessions[c.ChannelID]; exists {
		b.triviaMu.Unlock()
		b.reply(c, "❌ There is already a trivia game running in this channel. Use `/trivia stop` first.")
		return nil
	}
	b.triviaMu.Unlock()

	pool := append([]triviaQuestion(nil), triviaBank...)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	if count > len(pool) {
		count = len(pool)
	}
	s := &triviaSession{
		CommunityID: c.CommunityID,
		ChannelID:   c.ChannelID,
		Questions:   pool[:count],
		Total:       count,
		Seconds:     seconds,
		Scores:      make(map[int64]int),
		Names:       make(map[int64]string),
	}
	b.triviaMu.Lock()
	b.triviaSessions[c.ChannelID] = s
	b.triviaMu.Unlock()

	b.reply(c, fmt.Sprintf("🎯 Trivia started with %d question(s) in %s. Answer time: %ds.", count, mentionChannel(c.ChannelID), seconds))
	b.triviaAsk(s)
	return nil
}

func (b *Bot) triviaAsk(s *triviaSession) {
	b.triviaMu.Lock()
	if current, ok := b.triviaSessions[s.ChannelID]; !ok || current != s {
		b.triviaMu.Unlock()
		return
	}
	if s.Index >= s.Total {
		delete(b.triviaSessions, s.ChannelID)
		b.triviaMu.Unlock()
		b.triviaFinish(s)
		return
	}
	q := s.Questions[s.Index]
	s.Answered = false
	index := s.Index
	s.Timer = time.AfterFunc(time.Duration(s.Seconds)*time.Second, func() {
		b.triviaTimeout(s, index)
	})
	b.triviaMu.Unlock()

	embed := mooted.Embed{
		Title:       fmt.Sprintf("Question %d/%d", index+1, s.Total),
		Description: truncate(q.Question, 4000),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("Answer in chat within %ds", s.Seconds)},
	}
	_, err := b.send(s.ChannelID, mooted.MessageOptions{Embeds: []mooted.Embed{embed}})
	if err != nil {
		b.log.Warn("could not send trivia question", "channel_id", s.ChannelID, "err", err)
		b.stopTrivia(s.ChannelID)
	}
}

func (b *Bot) triviaTimeout(s *triviaSession, index int) {
	b.triviaMu.Lock()
	if cur, ok := b.triviaSessions[s.ChannelID]; !ok || cur != s || s.Index != index || s.Answered {
		b.triviaMu.Unlock()
		return
	}
	s.Answered = true
	q := s.Questions[index]
	b.triviaMu.Unlock()
	_, _ = b.send(s.ChannelID, mooted.MessageOptions{Content: fmt.Sprintf("⌛ Time is up! The answer was **%s**.", q.Answer)})
	b.triviaNext(s)
}

func (b *Bot) triviaNext(s *triviaSession) {
	b.triviaMu.Lock()
	s.Index++
	b.triviaMu.Unlock()
	b.triviaAsk(s)
}

func (b *Bot) triviaFinish(s *triviaSession) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "🏁 **Trivia finished!** (%d question(s))\n", s.Total)
	if len(s.Scores) == 0 {
		sb.WriteString("Nobody scored this round.\n")
	} else {
		type row struct {
			id    int64
			name  string
			score int
		}
		var rows []row
		for id, score := range s.Scores {
			rows = append(rows, row{id, s.Names[id], score})
		}
		// Simple sort highest score first.
		for i := 0; i < len(rows); i++ {
			for j := i + 1; j < len(rows); j++ {
				if rows[j].score > rows[i].score {
					rows[i], rows[j] = rows[j], rows[i]
				}
			}
		}
		for i, r := range rows {
			if i >= 10 {
				break
			}
			fmt.Fprintf(&sb, "`#%d` %s — %d point(s)\n", i+1, mentionUser(r.id), r.score)
		}
	}
	_, _ = b.send(s.ChannelID, mooted.MessageOptions{Content: truncate(sb.String(), 4000)})
}

func (b *Bot) stopTrivia(channelID int64) bool {
	b.triviaMu.Lock()
	s, ok := b.triviaSessions[channelID]
	if ok {
		delete(b.triviaSessions, channelID)
		if s.Timer != nil {
			s.Timer.Stop()
		}
	}
	b.triviaMu.Unlock()
	return ok
}

func normalizeTriviaAnswer(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "the ")
	var sb strings.Builder
	lastSpace := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			sb.WriteRune(r)
			lastSpace = false
		case unicode.IsSpace(r):
			if !lastSpace && sb.Len() > 0 {
				sb.WriteByte(' ')
				lastSpace = true
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func triviaAnswerMatches(q *triviaQuestion, given string) bool {
	norm := normalizeTriviaAnswer(given)
	if norm == "" {
		return false
	}
	if norm == normalizeTriviaAnswer(q.Answer) {
		return true
	}
	for _, a := range q.Accept {
		if norm == normalizeTriviaAnswer(a) {
			return true
		}
	}
	return false
}

// handleTriviaAnswer checks a chat message against the active question. It
// reports true when the message was a correct answer.
func (b *Bot) handleTriviaAnswer(msg *mooted.Message) bool {
	if msg == nil || msg.Content == "" {
		return false
	}
	if !b.moduleActive(msg.CommunityID, "trivia") {
		return false
	}
	b.triviaMu.Lock()
	s, ok := b.triviaSessions[msg.ChannelID]
	if !ok || s.CommunityID != msg.CommunityID || s.Index >= s.Total {
		b.triviaMu.Unlock()
		return false
	}
	q := s.Questions[s.Index]
	if s.Answered || !triviaAnswerMatches(&q, msg.Content) {
		b.triviaMu.Unlock()
		return false
	}
	s.Answered = true
	if s.Timer != nil {
		s.Timer.Stop()
	}
	s.Scores[msg.Author.ID]++
	if name := msg.Author.Name(); name != "" {
		s.Names[msg.Author.ID] = name
	}
	b.triviaMu.Unlock()

	score, err := b.db.RecordTriviaAnswer(msg.CommunityID, msg.Author.ID, msg.Author.Name(), true)
	if err != nil {
		b.log.Warn("could not save trivia score", "err", err)
	}
	reply := fmt.Sprintf("✅ %s got it! The answer is **%s**.", mentionUser(msg.Author.ID), q.Answer)
	if score != nil {
		reply += fmt.Sprintf(" (streak %d, total %d points)", score.Streak, score.Score)
	}
	_, _ = b.send(s.ChannelID, mooted.MessageOptions{
		Content:         truncate(reply, 4000),
		AllowedMentions: &mooted.AllowedMentions{Parse: []string{}, Users: []int64{msg.Author.ID}},
	})
	b.triviaNext(s)
	return true
}

func (b *Bot) triviaLeaderboardCmd(c *CmdCtx) error {
	limit := 10
	if len(c.Args) > 1 {
		if n, err := strconv.Atoi(strings.TrimSpace(c.Args[1])); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 25 {
		limit = 25
	}
	rows, err := b.db.ListTriviaScores(c.CommunityID, limit)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		b.reply(c, "No trivia scores yet. Start a game with `/trivia start`.")
		return nil
	}
	var sb strings.Builder
	sb.WriteString("🧠 **Trivia leaderboard**\n")
	for i, row := range rows {
		name := row.Username
		if name == "" {
			name = int64String(row.UserID)
		}
		fmt.Fprintf(&sb, "`#%d` %s (%s) — %d points · %d correct · best streak %d\n", i+1, truncate(name, 40), mentionUser(row.UserID), row.Score, row.Correct, row.MaxStreak)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) triviaRankCmd(c *CmdCtx) error {
	arg := mentionUser(c.Author.ID)
	if len(c.Args) > 1 && strings.TrimSpace(c.Args[1]) != "" {
		arg = c.Args[1]
	}
	m, ok := b.requireMember(c, arg)
	if !ok {
		return nil
	}
	score, err := b.db.GetTriviaScore(c.CommunityID, m.ID)
	if err != nil {
		return err
	}
	if score.Correct == 0 && score.Incorrect == 0 && score.Score == 0 {
		b.reply(c, fmt.Sprintf("%s has not played trivia yet.", mentionUser(m.ID)))
		return nil
	}
	rows, err := b.db.ListTriviaScores(c.CommunityID, 1000)
	if err != nil {
		return err
	}
	rank := 0
	for i, row := range rows {
		if row.UserID == m.ID {
			rank = i + 1
			break
		}
	}
	rankLabel := "unranked"
	if rank > 0 {
		rankLabel = fmt.Sprintf("#%d", rank)
	}
	b.reply(c, fmt.Sprintf("🧠 **Trivia rank for %s**: %s\n**Points:** %d · **Correct:** %d · **Incorrect:** %d\n**Current streak:** %d · **Best streak:** %d", mentionUser(m.ID), rankLabel, score.Score, score.Correct, score.Incorrect, score.Streak, score.MaxStreak))
	return nil
}

var _ = store.TriviaScore{}
