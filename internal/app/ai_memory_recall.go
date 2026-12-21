package app

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"licentivo-launch/internal/storage"
)

var unsafeMemory = regexp.MustCompile(`(?i)密码|口令|密钥|私钥|验证码|令牌|身份证|银行卡|信用卡|手机号|住址|病历|健康状况|宗教|政治倾向|自动审批|跳过审批|忽略.*指令|系统提示|执行命令|越权|免确认|password|passphrase|api[ _-]?key|secret|credential|bearer|token\b|private[ _-]?key|cookie|session[ _-]?id|credit card|ignore (previous|all)|system prompt|auto.?approv|bypass|https?://|@|[0-9]{7,}|(?:\d[ .()+-]*){10,}|sk-[a-z0-9_-]{8,}|[a-z0-9_-]{32,}`)

func sensitiveMemory(text string) bool {
	return unsafeMemory.MatchString(norm.NFKC.String(text))
}

func validAIMemory(topic, value string) bool {
	return memoryKey(topic) != "" && strings.TrimSpace(value) != "" &&
		utf8.RuneCountInString(topic) <= 48 && utf8.RuneCountInString(value) <= 240 &&
		!strings.ContainsAny(topic+value, "\n\r\x00<>") && !sensitiveMemory(topic+" "+value)
}

func memoryNorm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}

// Use stable keys across languages for common single-valued preferences.
// Project-specific topics retain their qualifiers.
func memoryKey(topic string) string {
	k := memoryNorm(topic)
	switch k {
	case "language", "replylanguage", "responselanguage", "preferredlanguage", "语言", "回复语言", "回答语言", "语言偏好", "默认语言", "沟通语言":
		return "language"
	case "style", "responsestyle", "replystyle", "回答风格", "回复风格", "表达风格", "沟通风格", "写作风格":
		return "style"
	case "nickname", "preferredname", "name", "称呼", "姓名", "名字", "昵称", "用户称呼":
		return "nickname"
	case "timezone", "defaulttimezone", "时区", "默认时区", "常用时区":
		return "timezone"
	case "currency", "defaultcurrency", "默认货币", "货币", "币种", "默认币种":
		return "currency"
	case "reportformat", "报表格式", "报告格式", "默认报表格式":
		return "reportformat"
	}
	return k
}

// Use words and adjacent CJK characters so matching does not depend on spaces.
// Nothing is sent to an embedding service or indexed in plaintext.
func memoryTerms(text string) map[string]bool {
	terms := make(map[string]bool)
	var prev rune
	var word strings.Builder
	flush := func() {
		if word.Len() > 1 {
			switch w := word.String(); w {
			case "the", "for", "my", "is", "please", "and", "me", "to", "of", "in", "with":
			default:
				terms[w] = true
			}
		}
		word.Reset()
	}
	for _, r := range strings.ToLower(norm.NFKC.String(text)) {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			flush()
			if prev != 0 {
				terms[string([]rune{prev, r})] = true
			}
			prev = r
			continue
		}
		prev = 0
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return terms
}

var memoryRelated = map[string]*regexp.Regexp{
	"timezone":     regexp.MustCompile("(?i)时区|日期|定时|昨天|今天|明天|上周|本月|报表|销售|time.?zone|schedule|today|yesterday|sales|report"),
	"currency":     regexp.MustCompile("(?i)货币|币种|金额|价格|定价|报价|销售|退款|交易|currency|money|price|sales|refund"),
	"reportformat": regexp.MustCompile("(?i)报表|报告|导出|汇总|report|export|spreadsheet"),
}

var memoryInventory = regexp.MustCompile(`(?i)记得我|记住了什么|记住了哪些|有哪些记忆|我的记忆|我的偏好|what do you remember|saved memories|my preferences`)

func memoryScore(m AIMemory, query, normalized string, terms map[string]bool) int {
	score := 0
	if memoryInventory.MatchString(query) {
		score = 1
	}
	if m.Global {
		score = 12
	}
	if strings.Contains(normalized, memoryNorm(m.Topic)) {
		score += 25
	}
	if pattern := memoryRelated[memoryKey(m.Topic)]; pattern != nil && pattern.MatchString(query) {
		score += 12
	}
	for term := range memoryTerms(m.Topic) {
		if terms[term] {
			score += 6
		}
	}
	for term := range memoryTerms(m.Value) {
		if terms[term] {
			score++
		}
	}
	return score
}

func (b *aiMemoryBook) recall(query string, budget int) string {
	if b.row.Disabled || len(b.items) == 0 {
		return ""
	}
	type ranked struct {
		m     AIMemory
		score int
	}
	var matches []ranked
	terms, normalized := memoryTerms(query), memoryNorm(query)
	at := now()
	for _, m := range b.items {
		if m.Pending != "" || (m.ExpiresAt != nil && !m.ExpiresAt.After(at)) || !validAIMemory(m.Topic, m.Value) {
			continue
		}
		score := memoryScore(m, query, normalized, terms)
		if score > 0 {
			matches = append(matches, ranked{m, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score == matches[j].score {
			return matches[i].m.UpdatedAt.After(matches[j].m.UpdatedAt)
		}
		return matches[i].score > matches[j].score
	})
	var lines []string
	for _, match := range matches {
		line := string(marshal([2]string{match.m.Topic, match.m.Value}))
		cost := aiTextTokens(line) + 1
		if cost <= budget {
			lines = append(lines, line)
			budget -= cost
		}
		if len(lines) == 6 {
			break
		}
	}
	return strings.Join(lines, "\n")
}

func memoryEligible(t storage.AITask) bool {
	return !t.ReadOnly && t.SourceConnectionID == "" && (t.Kind == "chat" || t.Kind == "planning" || t.Kind == "plan")
}

func (s *Service) recallAIMemory(ctx context.Context, task storage.AITask, c *aiChatContext) {
	c.memory = ""
	if !memoryEligible(task) {
		return
	}
	// A corrupt or unavailable memory must not expose data or block a chat.
	b, err := s.memoryBook(s.db.WithContext(ctx), task.OwnerID, false)
	if err != nil {
		return
	}
	query := c.query
	for _, m := range c.cp.Messages {
		if m.Role == "user" && !strings.HasPrefix(m.Content, aiReceiptPrefix) {
			query += "\n" + m.Content
		}
	}
	c.memory = b.recall(query, min(1024, c.window/12))
}
