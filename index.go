package decisionchain

import "sort"

type Index struct {
	Dataset     *Dataset
	Meetings    map[string]*Meeting
	Utterances  map[string]*Utterance
	Candidates  map[string]*Candidate
	Decisions   map[string]*Decision
	Evidence    map[string]*Evidence
	Actions     map[string]*Action
	Links       map[string]*Link
	Adjustments map[string]*Adjustment
	Revocations map[string]*Revocation
	Changes     map[string]*Change
	Outgoing    map[string][]Link
	Incoming    map[string][]Link
}

func BuildIndex(ds *Dataset) *Index {
	idx := &Index{
		Dataset:     ds,
		Meetings:    map[string]*Meeting{},
		Utterances:  map[string]*Utterance{},
		Candidates:  map[string]*Candidate{},
		Decisions:   map[string]*Decision{},
		Evidence:    map[string]*Evidence{},
		Actions:     map[string]*Action{},
		Links:       map[string]*Link{},
		Adjustments: map[string]*Adjustment{},
		Revocations: map[string]*Revocation{},
		Changes:     map[string]*Change{},
		Outgoing:    map[string][]Link{},
		Incoming:    map[string][]Link{},
	}
	for i := range ds.Meetings {
		meeting := &ds.Meetings[i]
		idx.Meetings[meeting.ID] = meeting
		for j := range meeting.Utterances {
			utterance := &meeting.Utterances[j]
			idx.Utterances[utterance.ID] = utterance
		}
	}
	for i := range ds.Candidates {
		item := &ds.Candidates[i]
		idx.Candidates[item.ID] = item
	}
	for i := range ds.Decisions {
		item := &ds.Decisions[i]
		idx.Decisions[item.ID] = item
	}
	for i := range ds.Evidence {
		item := &ds.Evidence[i]
		idx.Evidence[item.ID] = item
	}
	for i := range ds.Actions {
		item := &ds.Actions[i]
		idx.Actions[item.ID] = item
	}
	for i := range ds.Links {
		link := &ds.Links[i]
		idx.Links[link.ID] = link
		from := NodeKey(link.FromType, link.FromID)
		to := NodeKey(link.ToType, link.ToID)
		idx.Outgoing[from] = append(idx.Outgoing[from], *link)
		idx.Incoming[to] = append(idx.Incoming[to], *link)
	}
	for i := range ds.Adjustments {
		item := &ds.Adjustments[i]
		idx.Adjustments[item.ID] = item
	}
	for i := range ds.Revocations {
		item := &ds.Revocations[i]
		idx.Revocations[item.ID] = item
	}
	for i := range ds.Changes {
		item := &ds.Changes[i]
		idx.Changes[item.ID] = item
	}
	return idx
}

func NodeKey(typ, id string) string {
	return typ + ":" + id
}

func (idx *Index) EntityExists(typ, id string) bool {
	switch typ {
	case "meeting":
		_, ok := idx.Meetings[id]
		return ok
	case "utterance":
		_, ok := idx.Utterances[id]
		return ok
	case "candidate":
		_, ok := idx.Candidates[id]
		return ok
	case "decision":
		_, ok := idx.Decisions[id]
		return ok
	case "evidence":
		_, ok := idx.Evidence[id]
		return ok
	case "action":
		_, ok := idx.Actions[id]
		return ok
	case "link":
		_, ok := idx.Links[id]
		return ok
	case "adjustment":
		_, ok := idx.Adjustments[id]
		return ok
	case "revocation":
		_, ok := idx.Revocations[id]
		return ok
	case "change":
		_, ok := idx.Changes[id]
		return ok
	default:
		return false
	}
}

func (idx *Index) LinksFrom(typ, id, kind string) []Link {
	links := idx.Outgoing[NodeKey(typ, id)]
	return filterLinks(links, kind)
}

func (idx *Index) LinksTo(typ, id, kind string) []Link {
	links := idx.Incoming[NodeKey(typ, id)]
	return filterLinks(links, kind)
}

func filterLinks(links []Link, kind string) []Link {
	result := make([]Link, 0, len(links))
	for _, link := range links {
		if kind == "" || link.Kind == kind {
			result = append(result, link)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func UniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
