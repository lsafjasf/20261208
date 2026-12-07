package domain

func (r *Registry) Clause(id string) (Clause, bool) {
	for _, clause := range r.Clauses {
		if clause.ID == id {
			return clause, true
		}
	}
	return Clause{}, false
}

func (r *Registry) Metric(id string) (Metric, bool) {
	for _, metric := range r.Metrics {
		if metric.ID == id {
			return metric, true
		}
	}
	return Metric{}, false
}

func (r *Registry) Section(id string) (Section, bool) {
	for _, section := range r.Sections {
		if section.ID == id {
			return section, true
		}
	}
	return Section{}, false
}

func (r *Registry) Attachment(id string) (Attachment, bool) {
	for _, attachment := range r.Attachments {
		if attachment.ID == id {
			return attachment, true
		}
	}
	return Attachment{}, false
}

func (r *Registry) Claim(id string) (Claim, bool) {
	for _, claim := range r.Claims {
		if claim.ID == id {
			return claim, true
		}
	}
	return Claim{}, false
}

// EvidenceForMetric 返回某指标下的全部证据引用（含已失效引用）。
func (r *Registry) EvidenceForMetric(metricID string) []EvidenceRef {
	var refs []EvidenceRef
	for _, ref := range r.Evidence {
		if ref.MetricID == metricID {
			refs = append(refs, ref)
		}
	}
	return refs
}

// SignOffsForMetric 返回某指标的签核记录，按存储顺序（时间先后）排列。
func (r *Registry) SignOffsForMetric(metricID string) []SignOff {
	var signOffs []SignOff
	for _, signOff := range r.SignOffs {
		if signOff.MetricID == metricID {
			signOffs = append(signOffs, signOff)
		}
	}
	return signOffs
}
