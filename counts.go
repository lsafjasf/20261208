package decisionchain

type Counts struct {
	Actions     int `json:"actions"`
	Adjustments int `json:"adjustments"`
	Candidates  int `json:"candidates"`
	Changes     int `json:"changes"`
	Decisions   int `json:"decisions"`
	Evidence    int `json:"evidence"`
	Issues      int `json:"issues"`
	Links       int `json:"links"`
	Meetings    int `json:"meetings"`
	Overlaps    int `json:"overlaps"`
	Revocations int `json:"revocations"`
	Utterances  int `json:"utterances"`
}

func DatasetCounts(ds *Dataset, overlapCount, issueCount int) Counts {
	utterances := 0
	for _, meeting := range ds.Meetings {
		utterances += len(meeting.Utterances)
	}
	return Counts{
		Actions:     len(ds.Actions),
		Adjustments: len(ds.Adjustments),
		Candidates:  len(ds.Candidates),
		Changes:     len(ds.Changes),
		Decisions:   len(ds.Decisions),
		Evidence:    len(ds.Evidence),
		Issues:      issueCount,
		Links:       len(ds.Links),
		Meetings:    len(ds.Meetings),
		Overlaps:    overlapCount,
		Revocations: len(ds.Revocations),
		Utterances:  utterances,
	}
}
