package store

import "time"

// ReplaceCandidates is the only write an incremental scan performs. It rewrites
// the candidate table and deliberately never reads or writes Clusters, so a
// manual merge cannot be overwritten by scanning.
func (s *Store) ReplaceCandidates(in []Candidate) error {
	return s.Mutate(func(db *dbShape) error {
		next := map[string]*Candidate{}
		for i := range in {
			c := in[i]
			c.GeneratedAt = time.Now().UTC()
			next[candidateKey(c.ReportA, c.ReportB)] = &c
		}
		db.Candidates = next
		s.appendAudit(db, "candidate.scan", "system", map[string]any{
			"candidates": len(next),
		})
		return nil
	})
}

func (s *Store) ListCandidates() ([]Candidate, error) {
	var out []Candidate
	err := s.View(func(db *dbShape) error {
		for _, c := range db.Candidates {
			out = append(out, *c)
		}
		return nil
	})
	return out, err
}

// SetCandidateStatus lets reviewers accept/dismiss a suggestion without
// changing any cluster. Accepting only marks the candidate; the actual merge
// still goes through Merge so it is recorded as a manual decision.
func (s *Store) SetCandidateStatus(reportA, reportB, status, actor string) error {
	return s.Mutate(func(db *dbShape) error {
		c, ok := db.Candidates[candidateKey(reportA, reportB)]
		if !ok {
			return ErrNotFound
		}
		c.Status = status
		s.appendAudit(db, "candidate.status", actor, map[string]any{
			"reportA": reportA, "reportB": reportB, "status": status,
		})
		return nil
	})
}
