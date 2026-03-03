package scraper

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// DiscoverResult holds the parsed session index data.
type DiscoverResult struct {
	SessionURL   string
	DayLinks     []DayLink
	AgendaItems  []AgendaItem
	DayAgendaRef []DayAgendaRef
}

type DayLink struct {
	URL   string
	Label string
	Order int32
}

type AgendaItem struct {
	SourceAnchor *string
	SourceURL    string
	AgendaNumber *int32
	Title        string
	IsProcedural bool
}

type DayAgendaRef struct {
	QAnchor            string
	SourceURL          string
	SequenceInDay      int32
	AgendaSourceAnchor string
}

var dayLinkRe = regexp.MustCompile(`^\d+-\d+\.html$`)
var qAnchorRe = regexp.MustCompile(`#(q\d+)$`)
var leadingNumberRe = regexp.MustCompile(`^(\d+)\.`)

// FindBaseURL resolves the stenprot base URL from a source root.
func FindBaseURL(sourceRootURL string) string {
	base := strings.TrimRight(sourceRootURL, "/")
	if strings.Contains(base, "/eknih/") {
		return base
	}
	return base + "/eknih/2025ps/stenprot"
}

// DiscoverSession fetches the session index page and extracts day links, agenda items,
// and day-agenda references.
func DiscoverSession(sc *Scraper, sourceRootURL string, sessionNumber int32) (*DiscoverResult, error) {
	base := FindBaseURL(sourceRootURL)
	sessionCode := fmt.Sprintf("%03dschuz", sessionNumber)
	sessionURL := fmt.Sprintf("%s/%s/index.htm", base, sessionCode)

	doc, err := sc.FetchDocument(sessionURL)
	if err != nil {
		return nil, fmt.Errorf("discover session: %w", err)
	}

	result := &DiscoverResult{SessionURL: sessionURL}

	// Parse day links: anchors matching pattern like "1-1.html"
	dayOrder := int32(0)
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if !dayLinkRe.MatchString(href) {
			return
		}
		dayOrder++
		absURL := resolveURL(sessionURL, href)
		result.DayLinks = append(result.DayLinks, DayLink{
			URL:   absURL,
			Label: NormalizeWS(a.Text()),
			Order: dayOrder,
		})
	})

	// Parse agenda items: paragraphs containing links with #qN anchors.
	// Each paragraph may contain:
	//   a) A standalone q-link whose text is NOT "Projednávání" (e.g. "Zahájení schůze")
	//   b) A <b> title + a "Projednávání" q-link for a numbered agenda item
	// The first paragraph can contain both (a) and (b).
	agendaSeq := int32(0)
	doc.Find("p").Each(func(_ int, p *goquery.Selection) {
		qLinks := p.Find("a[href*='#q']")
		if qLinks.Length() == 0 {
			return
		}

		// Check for standalone q-links (not "Projednávání")
		qLinks.Each(func(_ int, ql *goquery.Selection) {
			linkText := NormalizeWS(ql.Text())
			if strings.HasPrefix(strings.ToLower(linkText), "projednávání") || linkText == "" {
				return
			}
			href, _ := ql.Attr("href")
			m := qAnchorRe.FindStringSubmatch(href)
			if m == nil {
				return
			}
			qAnchor := m[1]
			agendaSeq++

			baseHref := strings.SplitN(href, "#", 2)[0]
			sourceURL := resolveURL(sessionURL, baseHref)

			result.AgendaItems = append(result.AgendaItems, AgendaItem{
				SourceAnchor: &qAnchor,
				SourceURL:    sourceURL,
				AgendaNumber: nil,
				Title:        linkText,
				IsProcedural: isProceduralTitle(linkText),
			})
			result.DayAgendaRef = append(result.DayAgendaRef, DayAgendaRef{
				QAnchor:            qAnchor,
				SourceURL:          sourceURL,
				SequenceInDay:      agendaSeq,
				AgendaSourceAnchor: qAnchor,
			})
		})

		// Check for numbered agenda item: <b> title + "Projednávání" q-link
		bold := p.Find("b").First()
		if bold.Length() == 0 {
			return
		}
		// Find the "Projednávání" q-link
		var projedLink *goquery.Selection
		qLinks.Each(func(_ int, ql *goquery.Selection) {
			if strings.HasPrefix(strings.ToLower(NormalizeWS(ql.Text())), "projednávání") {
				projedLink = ql
			}
		})
		if projedLink == nil {
			return
		}

		href, _ := projedLink.Attr("href")
		m := qAnchorRe.FindStringSubmatch(href)
		if m == nil {
			return
		}
		qAnchor := m[1]
		title := NormalizeWS(bold.Text())

		var agendaNumber *int32
		if nm := leadingNumberRe.FindStringSubmatch(title); nm != nil {
			v, _ := strconv.Atoi(nm[1])
			n := int32(v)
			agendaNumber = &n
		}
		title = strings.TrimSpace(leadingNumberRe.ReplaceAllString(title, ""))
		agendaSeq++

		baseHref := strings.SplitN(href, "#", 2)[0]
		sourceURL := resolveURL(sessionURL, baseHref)

		result.AgendaItems = append(result.AgendaItems, AgendaItem{
			SourceAnchor: &qAnchor,
			SourceURL:    sourceURL,
			AgendaNumber: agendaNumber,
			Title:        title,
			IsProcedural: isProceduralTitle(title),
		})
		result.DayAgendaRef = append(result.DayAgendaRef, DayAgendaRef{
			QAnchor:            qAnchor,
			SourceURL:          sourceURL,
			SequenceInDay:      agendaSeq,
			AgendaSourceAnchor: qAnchor,
		})
	})

	return result, nil
}

func resolveURL(base, ref string) string {
	baseU, err := url.Parse(base)
	if err != nil {
		return ref
	}
	refU, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return baseU.ResolveReference(refU).String()
}

var proceduralPatterns = []string{
	"zahájení",
	"slib ",
	"slib poslan",
	"vyhlášení lhůt",
	"procedurální",
	"návrh termínu a pořadu",
	"informace o ustavení",
}

func isProceduralTitle(title string) bool {
	lower := strings.ToLower(title)
	for _, pat := range proceduralPatterns {
		if strings.Contains(lower, pat) {
			return true
		}
	}
	return false
}
