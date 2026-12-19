package main

import (
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"sort"
	"strconv"
	"strings"
	"time"
)

type questionRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type catalyst struct {
	Time     time.Time `json:"time"`
	Kind     string    `json:"kind"`
	Evidence string    `json:"evidence"`
}

func descriptionFields(raw string) map[string]string {
	fields := map[string]string{}
	for _, part := range strings.Split(raw, "|") {
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		if _, exists := fields[k]; exists {
			return nil
		}
		fields[k] = v
	}
	return fields
}
func marketCategory(name, description string) string {
	f := descriptionFields(description)
	if strings.HasPrefix(name, "template:sports") {
		return "Sports"
	}
	if strings.HasPrefix(name, "template:policyRate") {
		return "Macro"
	}
	if p := f["perp"]; p != "" {
		switch strings.ToUpper(p) {
		case "XYZ:SP500", "XYZ:CL", "XYZ:GOLD", "XYZ:SILVER":
			return "Macro"
		case "XYZ:NVDA", "XYZ:TSLA", "XYZ:AAPL", "XYZ:MSFT", "XYZ:GOOGL", "XYZ:AMZN", "XYZ:META":
			return "Technology"
		}
		// Unknown deployer tickers are not assumed to be cryptocurrencies.
		switch p {
		case "BTC", "ETH", "HYPE", "SOL", "DOGE", "XRP", "ADA", "AVAX", "SUI", "LINK", "BNB", "LTC", "BCH", "TRX", "ZEC":
			return "Crypto"
		}
	}
	if f["class"] == "priceBinary" || f["class"] == "priceBucket" {
		switch f["underlying"] {
		case "BTC", "ETH", "HYPE", "SOL", "DOGE":
			return "Crypto"
		}
	}
	if name == "template:aiModelHeadToHead" {
		return "Technology"
	}
	return "Other"
}
func verifiedCatalyst(name, raw string) *catalyst {
	if name == "template:binaryPrice" {
		if d, e := h.ParseDescription(name, raw).BinaryPrice(); e == nil {
			return &catalyst{d.TimeUTC, "Reference price observation", "binaryPrice typed template; averaging-window end, not confirmed settlement"}
		}
	}
	f := descriptionFields(raw)
	if name == "Recurring" && (f["class"] == "priceBinary" || f["class"] == "priceBucket") {
		if t, e := time.Parse("20060102-1504", f["expiry"]); e == nil && t.Format("20060102-1504") == f["expiry"] {
			return &catalyst{t, "Scheduled expiry", "documented Recurring expiry UTC; settlement report remains separate"}
		}
	}
	if name == "template:policyRateDecision" {
		if t, e := time.Parse("20060102-1504", f["scheduledDecision"]); e == nil && t.Format("20060102-1504") == f["scheduledDecision"] {
			return &catalyst{t, "Scheduled policy decision", "policyRateDecision scheduledDecision UTC; rescheduling possible"}
		}
	}
	return nil
}
func catalogue(s *h.OutcomeSnapshot) []market {
	result := []market{}
	for _, o := range s.Metadata.Outcomes {
		m := market{FeeScale: s.Metadata.FeeScale, DeployerFeeScale: o.DeployerFeeScale, ID: strconv.FormatUint(uint64(o.ID), 10), Name: o.Name, Description: o.Description, Sides: []string{o.SideSpecs[0].Name, o.SideSpecs[1].Name}, Quote: o.QuoteToken, Groups: []string{}, Questions: []questionRef{}, Category: marketCategory(o.Name, o.Description), Status: "unknown", Catalyst: verifiedCatalyst(o.Name, o.Description)}
		for _, link := range s.QuestionLinks(o.ID) {
			if q, ok := s.FindQuestion(link.Question); ok {
				qid := strconv.FormatUint(uint64(q.ID), 10)
				m.Groups = append(m.Groups, q.Name+" · "+qid)
				m.Questions = append(m.Questions, questionRef{qid, q.Name, q.Description})
				if ids, ok := q.SettledNamedOutcomes.Get(); ok {
					for _, id := range ids {
						if id == o.ID {
							m.Status = "reported-settled"
						}
					}
				}
				if m.Category == "Other" {
					m.Category = marketCategory(q.Name, q.Description)
				}
				if m.Catalyst == nil {
					m.Catalyst = verifiedCatalyst(q.Name, q.Description)
				}
			}
		}
		m.Underlying = assetFor(m.Name, m.Description)
		if (m.Name == "Recurring Named Outcome" || m.Name == "Recurring Fallback") && len(m.Questions) == 1 && m.Questions[0].Name == "Recurring" {
			m.Underlying = assetFor("Recurring", m.Questions[0].Description)
		}
		m.ResolutionDeadline = reportedDeadline(m)
		result = append(result, m)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// Preserve the venue's literal timestamp. The sports template does not
// include a timezone in the observed resolutionDeadline field.
func reportedDeadline(m market) string {
	var result string
	for _, def := range append([]questionRef{{Name: m.Name, Description: m.Description}}, m.Questions...) {
		switch def.Name {
		case "template:sportsContestWinner", "template:sportsContestResult", "template:sportsTournamentWinner":
			raw := descriptionFields(def.Description)["resolutionDeadline"]
			t, e := time.Parse("20060102-1504", raw)
			if e != nil || t.Format("20060102-1504") != raw || (result != "" && result != raw) {
				return ""
			}
			result = raw
		}
	}
	return result
}
