package model

func cloneSuggestion(in *Suggestion) *Suggestion {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func cloneField(in *FieldState) *FieldState {
	if in == nil {
		return nil
	}
	out := *in
	out.Suggestion = cloneSuggestion(in.Suggestion)
	return &out
}

func cloneSources(in []Source) []Source {
	if in == nil {
		return nil
	}
	out := make([]Source, len(in))
	for i, source := range in {
		out[i] = source
		if source.WithdrawnAt != nil {
			t := *source.WithdrawnAt
			out[i].WithdrawnAt = &t
		}
	}
	return out
}

func cloneConflicts(in []Conflict) []Conflict {
	if in == nil {
		return nil
	}
	out := make([]Conflict, len(in))
	for i, conflict := range in {
		out[i] = conflict
		if conflict.ResolvedAt != nil {
			t := *conflict.ResolvedAt
			out[i].ResolvedAt = &t
		}
	}
	return out
}

func CloneFields(in map[string]*FieldState) map[string]*FieldState {
	if in == nil {
		return nil
	}
	out := make(map[string]*FieldState, len(in))
	for name, field := range in {
		out[name] = cloneField(field)
	}
	return out
}

func CloneReport(in *Report) *Report {
	if in == nil {
		return nil
	}
	out := *in
	out.Fields = CloneFields(in.Fields)
	out.Sources = cloneSources(in.Sources)
	out.Conflicts = cloneConflicts(in.Conflicts)
	out.EvidenceIDs = append([]string(nil), in.EvidenceIDs...)
	return &out
}

func Snapshot(report *Report) ReportSnapshot {
	return ReportSnapshot{
		MatchKey:    report.MatchKey,
		Version:     report.Version,
		Status:      report.Status,
		Fields:      CloneFields(report.Fields),
		Sources:     cloneSources(report.Sources),
		Conflicts:   cloneConflicts(report.Conflicts),
		EvidenceIDs: append([]string(nil), report.EvidenceIDs...),
	}
}

func CloneSnapshot(in ReportSnapshot) ReportSnapshot {
	out := in
	out.Fields = CloneFields(in.Fields)
	out.Sources = cloneSources(in.Sources)
	out.Conflicts = cloneConflicts(in.Conflicts)
	out.EvidenceIDs = append([]string(nil), in.EvidenceIDs...)
	return out
}

func (r *Report) ActiveSources() int {
	count := 0
	for _, source := range r.Sources {
		if !source.Withdrawn {
			count++
		}
	}
	return count
}

func (r *Report) OpenConflicts() int {
	count := 0
	for _, conflict := range r.Conflicts {
		if conflict.Status == ConflictOpen {
			count++
		}
	}
	return count
}

func (r *Report) PendingSuggestions() int {
	count := 0
	for _, field := range r.Fields {
		if field.Suggestion != nil && field.Suggestion.Status == SuggestionPending {
			count++
		}
	}
	return count
}

func (r *Report) MissingRequired() int {
	count := 0
	for _, name := range RequiredFields {
		field := r.Fields[name]
		if field == nil || field.Value == "" {
			count++
		}
	}
	return count
}

func (r *Report) Unconfirmed() int {
	count := 0
	for _, field := range r.Fields {
		if field.Value != "" && !field.Confirmed {
			count++
		}
	}
	return count
}

func (r *Report) Title() string {
	if field := r.Fields[FieldTitle]; field != nil {
		if field.Value != "" {
			return field.Value
		}
	}
	for _, source := range r.Sources {
		if !source.Withdrawn && source.Subject != "" {
			return source.Subject
		}
	}
	return ""
}

func (r *Report) FieldValue(name string) string {
	if field := r.Fields[name]; field != nil {
		return field.Value
	}
	return ""
}

func (r *Report) Summary() ReportSummary {
	return ReportSummary{
		ID:              r.ID,
		Title:           r.Title(),
		Component:       r.FieldValue(FieldComponent),
		Severity:        r.FieldValue(FieldSeverity),
		Status:          r.Status,
		MatchKey:        r.MatchKey,
		Version:         r.Version,
		SourceCount:     len(r.Sources),
		ActiveSources:   r.ActiveSources(),
		Duplicate:       r.ActiveSources() > 1,
		OpenConflicts:   r.OpenConflicts(),
		MissingRequired: r.MissingRequired(),
		PendingSuggest:  r.PendingSuggestions(),
		ImpactScope:     r.FieldValue(FieldImpact),
		UpdatedAt:       r.UpdatedAt,
	}
}
