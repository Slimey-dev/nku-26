package scraper

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var noisePrefixes = []string{
	"Přejít na hlavní navigaci",
	"Přejít na navigaci sekce",
	"Nacházíte se:",
	"Dolů Další",
	"Horní část stránky",
	"Děkujeme za vaši návštěvu.",
	"© Poslanecká sněmovna Parlamentu České republiky",
	"Telefon na spojovatelku:",
	"Informace dle zákona 106/1999 Sb.",
}

var noiseExact = map[string]struct{}{
	"YouTube":                         {},
	"Facebook":                        {},
	"Twitter":                         {},
	"Instagram":                       {},
	"English":                         {},
	"Přihlásit/registrovat se do ISP": {},
}

var navNoiseRe = regexp.MustCompile(`^(Nahoru|Dolů|Minulý)\s+.*Další$`)

var monthReplacements = []struct {
	name string
	num  string
}{
	{"ledna", "1."},
	{"února", "2."},
	{"března", "3."},
	{"dubna", "4."},
	{"května", "5."},
	{"června", "6."},
	{"července", "7."},
	{"srpna", "8."},
	{"září", "9."},
	{"října", "10."},
	{"listopadu", "11."},
	{"prosince", "12."},
}

var wsRe = regexp.MustCompile(`\s+`)

// NormalizeWS collapses runs of whitespace (including non-breaking spaces) into a single space and trims.
func NormalizeWS(s string) string {
	// Replace non-breaking space (U+00A0) with regular space before collapsing
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}

var personIDRe = regexp.MustCompile(`[?&]id=(\d+)`)

// ParsePspPersonID extracts the numeric person ID from a PSP URL query parameter.
func ParsePspPersonID(url string) *int32 {
	m := personIDRe.FindStringSubmatch(url)
	if m == nil {
		return nil
	}
	v, _ := strconv.Atoi(m[1])
	i := int32(v)
	return &i
}

var voteGRe = regexp.MustCompile(`[?&]g=(\d+)`)

// ParseVoteG extracts the numeric vote ID (g parameter) from a PSP URL.
func ParseVoteG(url string) *int32 {
	m := voteGRe.FindStringSubmatch(url)
	if m == nil {
		return nil
	}
	v, _ := strconv.Atoi(m[1])
	i := int32(v)
	return &i
}

// ParseCzDatetime parses Czech datetime strings like "1. 3. 2025 14:30:00".
func ParseCzDatetime(raw string) *string {
	value := NormalizeWS(raw)
	for _, fmt := range []string{"2. 1. 2006 15:04:05", "2. 1. 2006 15:04"} {
		t, err := time.Parse(fmt, value)
		if err == nil {
			s := t.Format(time.RFC3339)
			return &s
		}
	}
	return nil
}

// ParseCzDate parses Czech date strings like "1. 3. 2025" or "1.3.2025".
func ParseCzDate(raw string) *string {
	value := NormalizeWS(raw)
	for _, fmt := range []string{"2. 1. 2006", "2.1.2006"} {
		t, err := time.Parse(fmt, value)
		if err == nil {
			s := t.Format("2006-01-02")
			return &s
		}
	}
	return nil
}

// ParseLongCzDate parses dates with Czech month names like "1. ledna 2025".
func ParseLongCzDate(raw string) *string {
	value := NormalizeWS(raw)
	for _, r := range monthReplacements {
		value = strings.ReplaceAll(value, r.name, r.num)
	}
	return ParseCzDate(value)
}

// IsNoiseText returns true if the text is navigational/boilerplate noise.
func IsNoiseText(text string) bool {
	if text == "" {
		return true
	}
	if _, ok := noiseExact[text]; ok {
		return true
	}
	if navNoiseRe.MatchString(text) {
		return true
	}
	for _, prefix := range noisePrefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// SelectSpeechParagraphs selects content paragraphs from a speech page,
// filtering out navigation and print-only elements.
func SelectSpeechParagraphs(doc *goquery.Document) []*goquery.Selection {
	mainContent := doc.Find("#main-content")
	var container *goquery.Selection
	if mainContent.Length() > 0 {
		container = mainContent
	} else {
		container = doc.Selection
	}

	var result []*goquery.Selection
	container.Find("p").Each(func(_ int, p *goquery.Selection) {
		if hasAnyClass(p, "no-print", "links") {
			return
		}
		// Skip if any parent has document-nav or no-print class
		inHidden := false
		p.Parents().Each(func(_ int, parent *goquery.Selection) {
			if hasAnyClass(parent, "document-nav", "no-print") {
				inHidden = true
			}
		})
		if inHidden {
			return
		}
		result = append(result, p)
	})
	return result
}

func hasAnyClass(s *goquery.Selection, names ...string) bool {
	class, exists := s.Attr("class")
	if !exists {
		return false
	}
	classes := strings.Fields(class)
	for _, c := range classes {
		for _, n := range names {
			if c == n {
				return true
			}
		}
	}
	return false
}
