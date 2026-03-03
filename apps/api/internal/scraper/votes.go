package scraper

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// VotesResult holds all vote data scraped from the session vote list.
type VotesResult struct {
	Votes      []Vote
	VoteTotals []VoteTotals
	Ballots    []Ballot
	MemberIDs  []int32
}

type Vote struct {
	PspVoteIDG          int32
	VoteNumberInSession int32
	AgendaSourceAnchor  *string
	Title               string
	VotedAt             *string
	ResultLabel         string
	ResultPassed        bool
	SourceVoteListURL   string
	SourceRollcallURL   string
}

type VoteTotals struct {
	PspVoteIDG     int32
	PresentCount   *int32
	NeededCount    *int32
	YesCount       *int32
	NoCount        *int32
	AbstainCount   *int32
	ExcusedCount   *int32
	NotLoggedCount *int32
}

type Ballot struct {
	PspVoteIDG        int32
	MemberPspPersonID int32
	ClubNameAtVote    *string
	BallotCode        string
	BallotLabel       string
	SourceURL         string
}

var (
	hlasyRe     = regexp.MustCompile(`hlasy\.sqw\?g=\d+`)
	presentRe   = regexp.MustCompile(`Přítomno:\s*(\d+)`)
	neededRe    = regexp.MustCompile(`Je třeba:\s*(\d+)`)
	yesRe       = regexp.MustCompile(`Ano:\s*(\d+)`)
	noRe        = regexp.MustCompile(`Ne:\s*(\d+)`)
	abstainRe   = regexp.MustCompile(`Zdržel se:\s*(\d+)`)
	excusedRe   = regexp.MustCompile(`Omluven:\s*(\d+)`)
	notLoggedRe = regexp.MustCompile(`Nepřihlášen:\s*(\d+)`)
	ballotRe    = regexp.MustCompile(`^([ANZM0])\s+`)
)

// ScrapeVotes fetches the vote list for a session and parses all votes, totals, and ballots.
func ScrapeVotes(sc *Scraper, sourceRootURL string, termNumber, sessionNumber int32) (*VotesResult, error) {
	base := FindBaseURL(sourceRootURL)
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	voteListURL := fmt.Sprintf("%s://%s/sqw/phlasa.sqw?o=%d&s=%d&pg=1",
		u.Scheme, u.Host, termNumber, sessionNumber)

	doc, err := sc.FetchDocument(voteListURL)
	if err != nil {
		return nil, fmt.Errorf("scrape votes: %w", err)
	}

	result := &VotesResult{}
	memberIDSet := map[int32]struct{}{}

	// Phase 1: Parse vote list to collect metadata and rollcall URLs.
	type voteRow struct {
		vote        Vote
		rollcallURL string
	}
	var rows []voteRow

	doc.Find("table tr").Each(func(_ int, row *goquery.Selection) {
		cols := row.Find("td")
		if cols.Length() < 6 {
			return
		}

		col1 := cols.Eq(1)
		voteLink := col1.Find("a").FilterFunction(func(_ int, a *goquery.Selection) bool {
			href, exists := a.Attr("href")
			return exists && hlasyRe.MatchString(href)
		}).First()
		if voteLink.Length() == 0 {
			return
		}

		href, _ := voteLink.Attr("href")
		rollcallURL := resolveURL(voteListURL, href)
		g := ParseVoteG(rollcallURL)
		if g == nil {
			return
		}

		voteNoStr := NormalizeWS(voteLink.Text())
		voteNo, _ := strconv.Atoi(voteNoStr)
		title := NormalizeWS(cols.Eq(3).Text())
		votedAt := ParseCzDatetime(NormalizeWS(cols.Eq(4).Text()))
		resultLabel := NormalizeWS(cols.Eq(5).Text())

		rows = append(rows, voteRow{
			vote: Vote{
				PspVoteIDG:          *g,
				VoteNumberInSession: int32(voteNo),
				AgendaSourceAnchor:  nil,
				Title:               title,
				VotedAt:             votedAt,
				ResultLabel:         resultLabel,
				ResultPassed:        strings.Contains(strings.ToLower(resultLabel), "přijat"),
				SourceVoteListURL:   voteListURL,
				SourceRollcallURL:   rollcallURL,
			},
			rollcallURL: rollcallURL,
		})
	})

	// Phase 2: Pre-fetch all rollcall pages concurrently.
	rollcallURLs := make([]string, len(rows))
	for i, r := range rows {
		rollcallURLs[i] = r.rollcallURL
	}
	rollDocs := prefetchDocsVotes(sc, rollcallURLs)

	// Phase 3: Process rollcall results in order.
	for _, r := range rows {
		result.Votes = append(result.Votes, r.vote)

		rollDoc, ok := rollDocs[r.rollcallURL]
		if !ok {
			continue
		}
		rollText := NormalizeWS(rollDoc.Text())

		result.VoteTotals = append(result.VoteTotals, VoteTotals{
			PspVoteIDG:     r.vote.PspVoteIDG,
			PresentCount:   extractInt(presentRe, rollText),
			NeededCount:    extractInt(neededRe, rollText),
			YesCount:       extractInt(yesRe, rollText),
			NoCount:        extractInt(noRe, rollText),
			AbstainCount:   extractInt(abstainRe, rollText),
			ExcusedCount:   extractInt(excusedRe, rollText),
			NotLoggedCount: extractInt(notLoggedRe, rollText),
		})

		rollDoc.Find("h2").Each(func(_ int, h2 *goquery.Selection) {
			heading := NormalizeWS(h2.Text())
			if !strings.Contains(heading, "(") {
				return
			}
			clubName := strings.TrimSpace(strings.SplitN(heading, "(", 2)[0])
			ul := h2.NextFiltered("ul")
			if ul.Length() == 0 {
				h2.NextAll().EachWithBreak(func(_ int, s *goquery.Selection) bool {
					if goquery.NodeName(s) == "ul" {
						ul = s
						return false
					}
					return goquery.NodeName(s) != "h2" && goquery.NodeName(s) != "h3"
				})
			}
			if ul.Length() == 0 {
				return
			}
			ul.Find("li").Each(func(_ int, li *goquery.Selection) {
				liText := NormalizeWS(li.Text())
				ballotCode := ""
				if m := ballotRe.FindStringSubmatch(liText); m != nil {
					ballotCode = m[1]
				}
				personLink := li.Find("a").FilterFunction(func(_ int, a *goquery.Selection) bool {
					href, exists := a.Attr("href")
					return exists && detailSqwRe.MatchString(href)
				}).First()
				if personLink.Length() == 0 {
					return
				}
				pHref, _ := personLink.Attr("href")
				memberID := ParsePspPersonID(pHref)
				if memberID == nil {
					return
				}
				memberIDSet[*memberID] = struct{}{}
				result.Ballots = append(result.Ballots, Ballot{
					PspVoteIDG:        r.vote.PspVoteIDG,
					MemberPspPersonID: *memberID,
					ClubNameAtVote:    &clubName,
					BallotCode:        ballotCode,
					BallotLabel:       liText,
					SourceURL:         r.rollcallURL,
				})
			})
		})
	}

	for id := range memberIDSet {
		result.MemberIDs = append(result.MemberIDs, id)
	}

	return result, nil
}

func extractInt(re *regexp.Regexp, text string) *int32 {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	v, _ := strconv.Atoi(m[1])
	i := int32(v)
	return &i
}

// prefetchDocsVotes fetches multiple URLs concurrently and returns a map of URL→Document.
func prefetchDocsVotes(sc *Scraper, urls []string) map[string]*goquery.Document {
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
