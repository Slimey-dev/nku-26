package scraper

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// DayResult holds all data scraped from a single session day.
type DayResult struct {
	DayURL     string
	DayDate    *string
	DayOrder   int32
	Utterances []Utterance
	Chunks     []Chunk
	MemberIDs  []int32 // unique PSP person IDs seen in this day
}

type Utterance struct {
	DayURL             string
	AgendaSourceAnchor *string
	MemberPspPersonID  *int32
	SpeakerLabelRaw    *string
	SpeakerRoleRaw     *string
	UtteranceSeq       int32
	TextRaw            string
	TextClean          string
	SourceSpeechURL    string
	SourceAnchor       *string
	AudioURL           *string
	VideoRef           *string
}

type Chunk struct {
	DayURL             string
	AgendaSourceAnchor *string
	ChunkSeq           int32
	TextRaw            string
	TextClean          string
	SourceURL          string
}

var speechLinkRe = regexp.MustCompile(`/s\d+\.htm`)
var speakerPrefixRe = regexp.MustCompile(`^[^:]{1,160}:\s*`)
var detailSqwRe = regexp.MustCompile(`detail\.sqw\?[^"]*id=\d+`)
var dayDateRe = regexp.MustCompile(`(\d{1,2}\.\s*\p{L}+\s*\d{4})`)
var qAnchorIDRe = regexp.MustCompile(`^q\d+$`)

// ScrapeDay fetches and parses a single session-day page, including all speeches and chunks.
func ScrapeDay(sc *Scraper, dayURL string, dayOrder int32) (*DayResult, error) {
	doc, err := sc.FetchDocument(dayURL)
	if err != nil {
		return nil, err
	}

	result := &DayResult{
		DayURL:   dayURL,
		DayOrder: dayOrder,
	}

	// Parse day date from h1
	h1 := doc.Find("h1").First()
	if h1.Length() > 0 {
		h1Text := NormalizeWS(h1.Text())
		if m := dayDateRe.FindString(h1Text); m != "" {
			result.DayDate = ParseLongCzDate(m)
		}
	}

	// Build mapping: speech/chunk URL → q-anchor (agenda source anchor).
	// Walk through #main-content children tracking the current q-anchor.
	speechAgenda := map[string]string{} // speech URL → qAnchor
	chunkAgenda := map[string]string{}  // chunk URL → qAnchor
	currentQAnchor := ""
	mainContent := doc.Find("#main-content")
	if mainContent.Length() == 0 {
		mainContent = doc.Selection
	}
	mainContent.Find("a[id], a[name], a[href]").Each(func(_ int, a *goquery.Selection) {
		// Check if this is a q-anchor marker
		if id, exists := a.Attr("id"); exists && qAnchorIDRe.MatchString(id) {
			currentQAnchor = id
			return
		}
		if name, exists := a.Attr("name"); exists && qAnchorIDRe.MatchString(name) {
			currentQAnchor = name
			return
		}
		// Check if this is a speech or chunk link
		href, exists := a.Attr("href")
		if !exists || currentQAnchor == "" {
			return
		}
		absURL := stripFragment(resolveURL(dayURL, href))
		if speechLinkRe.MatchString(absURL) {
			speechAgenda[absURL] = currentQAnchor
		} else if strings.Contains(absURL, "/bqbs/") && strings.HasSuffix(absURL, ".htm") {
			chunkAgenda[absURL] = currentQAnchor
		}
	})

	// Collect speech and chunk links (preserve order via sorted keys)
	speechSet := map[string]struct{}{}
	chunkSet := map[string]struct{}{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		absURL := stripFragment(resolveURL(dayURL, href))
		if speechLinkRe.MatchString(absURL) {
			speechSet[absURL] = struct{}{}
		} else if strings.Contains(absURL, "/bqbs/") && strings.HasSuffix(absURL, ".htm") {
			chunkSet[absURL] = struct{}{}
		}
	})

	chunkLinks := sortedKeys(chunkSet)

	// Pre-fetch initial speech documents concurrently.
	speechDocs := prefetchDocs(sc, sortedKeys(speechSet))

	// Discover additional speech pages via navigation links.
	// Some speech pages (e.g. multi-page oath ceremonies) are not linked
	// from the day page but are reachable via "Další"/"Minulý" navigation.
	for {
		var toFetch []string
		for srcURL, srcDoc := range speechDocs {
			srcDoc.Find("a.prev, a.next").Each(func(_ int, a *goquery.Selection) {
				href, exists := a.Attr("href")
				if !exists {
					return
				}
				absURL := stripFragment(resolveURL(srcURL, href))
				if speechLinkRe.MatchString(absURL) {
					if _, ok := speechSet[absURL]; !ok {
						speechSet[absURL] = struct{}{}
						toFetch = append(toFetch, absURL)
						// Inherit agenda anchor from the linking page.
						if qa, ok := speechAgenda[srcURL]; ok {
							if _, exists := speechAgenda[absURL]; !exists {
								speechAgenda[absURL] = qa
							}
						}
					}
				}
			})
		}
		if len(toFetch) == 0 {
			break
		}
		for k, v := range prefetchDocs(sc, toFetch) {
			speechDocs[k] = v
		}
	}

	speechLinks := sortedKeys(speechSet)

	// Parse speeches (sequential to preserve utterance ordering)
	memberIDs := map[int32]struct{}{}
	utteranceSeq := int32(0)
	for _, speechURL := range speechLinks {
		speechDoc, ok := speechDocs[speechURL]
		if !ok {
			continue
		}

		// Look up agenda anchor for this speech URL
		var agendaAnchor *string
		if qa, ok := speechAgenda[speechURL]; ok {
			agendaAnchor = &qa
		}

		var currentSpeakerLabel *string
		var currentSpeakerRole *string
		var currentMemberID *int32

		paragraphs := SelectSpeechParagraphs(speechDoc)
		for idx, p := range paragraphs {
			text := NormalizeWS(p.Text())
			if IsNoiseText(text) {
				continue
			}

			var speakerLabel, speakerRole *string
			var memberID *int32

			// Check for person link in paragraph
			personLink := p.Find("a").FilterFunction(func(_ int, a *goquery.Selection) bool {
				href, exists := a.Attr("href")
				return exists && detailSqwRe.MatchString(href)
			}).First()

			if personLink.Length() > 0 {
				label := NormalizeWS(personLink.Text())
				speakerLabel = &label
				role := "speaker"
				speakerRole = &role
				href, _ := personLink.Attr("href")
				memberID = ParsePspPersonID(href)

				currentSpeakerLabel = speakerLabel
				currentSpeakerRole = speakerRole
				currentMemberID = memberID

				// Remove inlined "Speaker Name:" prefix
				text = strings.TrimSpace(speakerPrefixRe.ReplaceAllString(text, ""))
			} else if currentSpeakerLabel != nil || currentMemberID != nil {
				speakerLabel = currentSpeakerLabel
				speakerRole = currentSpeakerRole
				memberID = currentMemberID
			}

			if text == "" {
				continue
			}

			utteranceSeq++
			anchor := fmt.Sprintf("p%04d", idx+1)
			result.Utterances = append(result.Utterances, Utterance{
				DayURL:             dayURL,
				AgendaSourceAnchor: agendaAnchor,
				MemberPspPersonID:  memberID,
				SpeakerLabelRaw:    speakerLabel,
				SpeakerRoleRaw:     speakerRole,
				UtteranceSeq:       utteranceSeq,
				TextRaw:            text,
				TextClean:          NormalizeWS(text),
				SourceSpeechURL:    speechURL,
				SourceAnchor:       &anchor,
				AudioURL:           nil,
				VideoRef:           nil,
			})

			if memberID != nil {
				memberIDs[*memberID] = struct{}{}
			}
		}
	}

	// Pre-fetch all chunk documents concurrently.
	chunkDocs := prefetchDocs(sc, chunkLinks)

	// Parse chunks (sequential for ordering)
	for chunkIdx, chunkURL := range chunkLinks {
		chunkDoc, ok := chunkDocs[chunkURL]
		if !ok {
			continue
		}

		// Look up agenda anchor for this chunk URL
		var chunkAgendaAnchor *string
		if qa, ok := chunkAgenda[chunkURL]; ok {
			chunkAgendaAnchor = &qa
		}

		var texts []string
		chunkDoc.Find("p").Each(func(_ int, p *goquery.Selection) {
			t := strings.TrimSpace(p.Text())
			if t != "" {
				texts = append(texts, t)
			}
		})
		chunkText := NormalizeWS(strings.Join(texts, " "))
		if chunkText != "" {
			result.Chunks = append(result.Chunks, Chunk{
				DayURL:             dayURL,
				AgendaSourceAnchor: chunkAgendaAnchor,
				ChunkSeq:           int32(chunkIdx + 1),
				TextRaw:            chunkText,
				TextClean:          NormalizeWS(chunkText),
				SourceURL:          chunkURL,
			})
		}
	}

	for id := range memberIDs {
		result.MemberIDs = append(result.MemberIDs, id)
	}

	return result, nil
}

// stripFragment removes the #fragment portion from a URL.
func stripFragment(rawURL string) string {
	if i := strings.IndexByte(rawURL, '#'); i >= 0 {
		return rawURL[:i]
	}
	return rawURL
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// prefetchDocs fetches multiple URLs concurrently and returns a map of URL→Document.
// Failed fetches are silently omitted.
func prefetchDocs(sc *Scraper, urls []string) map[string]*goquery.Document {
	docs := make(map[string]*goquery.Document, len(urls))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, u := range urls {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()
			doc, err := sc.FetchDocument(url)
			if err != nil {
				return
			}
			mu.Lock()
			docs[url] = doc
			mu.Unlock()
		}(u)
	}
	wg.Wait()
	return docs
}
