package scraper

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// MembersResult holds parsed member profiles and affiliations.
type MembersResult struct {
	Members      []Member
	Affiliations []Affiliation
}

type Member struct {
	PspPersonID     int32
	FullName        string
	TitlesPrefix    *string
	TitlesSuffix    *string
	BirthDate       *string
	ElectoralRegion *string
	CandidateParty  *string
	ProfileURL      string
}

type Affiliation struct {
	MemberPspPersonID int32
	AffiliationType   string
	AffiliationName   string
	ValidFrom         *string
	ValidTo           *string
	SourceURL         string
}

var (
	birthRe     = regexp.MustCompile(`Narozena?:\s*(\d{1,2}\.\s*\d{1,2}\.\s*\d{4})`)
	birthYearRe = regexp.MustCompile(`Narozena?:\s*v\s+roce\s+(\d{4})`)
	regionRe    = regexp.MustCompile(`Volební kraj:\s*(.+?)\s+Zvolen`)
	candidateRe = regexp.MustCompile(`Zvolen[ay]? na kandidátce:\s*(.+)`)
	affDateRe   = regexp.MustCompile(`od\s+(\d{1,2}\.\s*\d{1,2}\.\s*\d{4})`)
)

// ScrapeMembers fetches member profile pages and parses name, birth, region, party, and club affiliations.
func ScrapeMembers(sc *Scraper, sourceRootURL string, termNumber int32, pspIDs []int32) (*MembersResult, error) {
	base := FindBaseURL(sourceRootURL)
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	root := fmt.Sprintf("%s://%s", u.Scheme, u.Host)

	result := &MembersResult{}

	// Build profile URLs and pre-fetch all concurrently.
	profileURLs := make(map[int32]string, len(pspIDs))
	fetchURLs := make([]string, 0, len(pspIDs))
	for _, pspID := range pspIDs {
		profileURL := fmt.Sprintf("%s/sqw/detail.sqw?id=%d&o=%d&l=cz", root, pspID, termNumber)
		profileURLs[pspID] = profileURL
		fetchURLs = append(fetchURLs, profileURL)
	}
	memberDocs := prefetchDocsMember(sc, fetchURLs)

	for _, pspID := range pspIDs {
		profileURL := profileURLs[pspID]
		doc, ok := memberDocs[profileURL]
		if !ok {
			continue
		}

		h1 := doc.Find("#main-content h1").First()
		fullName := fmt.Sprintf("ID %d", pspID)
		if h1.Length() > 0 {
			fullName = NormalizeWS(h1.Text())
		}

		// Extract bio info from the figcaption area (avoids navigation noise contamination)
		figcaption := doc.Find(".figcaption").First()
		var bioText string
		if figcaption.Length() > 0 {
			bioText = NormalizeWS(figcaption.Text())
		} else {
			bioText = NormalizeWS(doc.Text())
		}

		var birthDate, electoralRegion, candidateParty *string
		if m := birthRe.FindStringSubmatch(bioText); m != nil {
			birthDate = ParseCzDate(m[1])
		} else if m := birthYearRe.FindStringSubmatch(bioText); m != nil {
			d := m[1] + "-01-01"
			birthDate = &d
		}
		if m := regionRe.FindStringSubmatch(bioText); m != nil {
			r := NormalizeWS(m[1])
			electoralRegion = &r
		}
		if m := candidateRe.FindStringSubmatch(bioText); m != nil {
			c := NormalizeWS(m[1])
			// Strip ", navrhovatel ..." suffix to get just the coalition name
			if idx := strings.Index(c, ","); idx >= 0 {
				c = strings.TrimSpace(c[:idx])
			}
			candidateParty = &c
		}

		// Parse academic titles from full name
		titlesPrefix, _, titlesSuffix := parseTitles(fullName)
		var titlesPrefixPtr, titlesSuffixPtr *string
		if titlesPrefix != "" {
			titlesPrefixPtr = &titlesPrefix
		}
		if titlesSuffix != "" {
			titlesSuffixPtr = &titlesSuffix
		}

		result.Members = append(result.Members, Member{
			PspPersonID:     pspID,
			FullName:        fullName,
			TitlesPrefix:    titlesPrefixPtr,
			TitlesSuffix:    titlesSuffixPtr,
			BirthDate:       birthDate,
			ElectoralRegion: electoralRegion,
			CandidateParty:  candidateParty,
			ProfileURL:      profileURL,
		})

		// Parse club affiliations
		doc.Find("h2, h3").Each(func(_ int, heading *goquery.Selection) {
			if strings.ToLower(NormalizeWS(heading.Text())) != "klub" {
				return
			}
			ul := heading.NextFiltered("ul")
			if ul.Length() == 0 {
				heading.NextAll().EachWithBreak(func(_ int, s *goquery.Selection) bool {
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
				clubName := regexp.MustCompile(`,.*$`).ReplaceAllString(liText, "")
				var validFrom *string
				if m := affDateRe.FindStringSubmatch(liText); m != nil {
					validFrom = ParseCzDate(m[1])
				}
				result.Affiliations = append(result.Affiliations, Affiliation{
					MemberPspPersonID: pspID,
					AffiliationType:   "club",
					AffiliationName:   clubName,
					ValidFrom:         validFrom,
					ValidTo:           nil,
					SourceURL:         profileURL,
				})
			})
		})

		// Add candidate party as affiliation
		if candidateParty != nil {
			result.Affiliations = append(result.Affiliations, Affiliation{
				MemberPspPersonID: pspID,
				AffiliationType:   "candidate_party",
				AffiliationName:   *candidateParty,
				ValidFrom:         nil,
				ValidTo:           nil,
				SourceURL:         profileURL,
			})
		}
	}

	return result, nil
}

// Czech academic title prefixes, ordered longest-first to avoid partial matches.
var titlePrefixes = []string{
	"Ing. arch.", "ak. mal.", "ak. soch.",
	"prof.", "doc.",
	"MUDr.", "MVDr.", "PhDr.", "JUDr.", "RNDr.", "PaedDr.", "RSDr.",
	"ThDr.", "ICDr.", "MDDr.", "ThLic.", "ThMgr.", "PhMr.",
	"Ing.", "Mgr.", "Bc.",
}

var titleSuffixes = map[string]bool{
	"Ph.D.": true, "CSc.": true, "MBA": true, "MPA": true,
	"DiS.": true, "DrSc.": true, "DSc.": true, "LL.M.": true,
	"BBA": true, "MSc.": true, "MPH": true,
}

// parseTitles splits a Czech full name into academic prefix, core name, and suffix.
func parseTitles(fullName string) (prefix, coreName, suffix string) {
	rest := strings.TrimSpace(fullName)
	var prefixParts []string

	for {
		found := false
		for _, t := range titlePrefixes {
			if strings.HasPrefix(rest, t) {
				prefixParts = append(prefixParts, t)
				rest = strings.TrimSpace(rest[len(t):])
				found = true
				break
			}
		}
		// Handle "et" connector (e.g., "Ing. et Ing.")
		if !found && strings.HasPrefix(rest, "et ") {
			prefixParts = append(prefixParts, "et")
			rest = strings.TrimSpace(rest[3:])
			found = true
		}
		if !found {
			break
		}
	}

	coreName = rest

	// Check for suffix titles after comma
	if idx := strings.Index(coreName, ","); idx >= 0 {
		potentialSuffix := strings.TrimSpace(coreName[idx+1:])
		parts := strings.Split(potentialSuffix, ",")
		allTitles := true
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" && !titleSuffixes[p] {
				allTitles = false
				break
			}
		}
		if allTitles && potentialSuffix != "" {
			suffix = potentialSuffix
			coreName = strings.TrimSpace(coreName[:idx])
		}
	}

	if len(prefixParts) > 0 {
		prefix = strings.Join(prefixParts, " ")
	}

	return prefix, coreName, suffix
}

// prefetchDocsMember fetches multiple URLs concurrently and returns a map of URL→Document.
func prefetchDocsMember(sc *Scraper, urls []string) map[string]*goquery.Document {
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
