package store

import (
	"errors"
	"fmt"
	"time"
)

// IngestReport stores a brand-new feedback report. It does not touch any
// existing cluster: merged-in feedback always stays independently splittable.
func (s *Store) IngestReport(r *Report) error {
	if r.ID == "" {
		r.ID = NewID("rpt")
	}
	r.CreatedAt = time.Now().UTC()
	return s.Mutate(func(db *dbShape) error {
		if _, exists := db.Reports[r.ID]; exists {
			return fmt.Errorf("report %s already exists", r.ID)
		}
		db.Reports[r.ID] = r
		s.appendAudit(db, "report.ingest", "system", map[string]any{
			"reportId": r.ID, "source": r.Source,
		})
		return nil
	})
}

func (s *Store) GetReport(id string) (*Report, error) {
	var out *Report
	err := s.View(func(db *dbShape) error {
		r, ok := db.Reports[id]
		if !ok {
			return ErrNotFound
		}
		cp := *r
		cp.Attachments = append([]Attachment(nil), r.Attachments...)
		out = &cp
		return nil
	})
	return out, err
}

func (s *Store) ListReports() ([]Report, error) {
	var out []Report
	err := s.View(func(db *dbShape) error {
		for _, r := range db.Reports {
			out = append(out, *r)
		}
		return nil
	})
	return out, err
}

func (s *Store) ListClusters() ([]Cluster, error) {
	var out []Cluster
	err := s.View(func(db *dbShape) error {
		for _, c := range db.Clusters {
			out = append(out, *c)
		}
		return nil
	})
	return out, err
}

func (s *Store) GetCluster(id string) (*Cluster, error) {
	var out *Cluster
	err := s.View(func(db *dbShape) error {
		c, ok := db.Clusters[id]
		if !ok {
			return ErrNotFound
		}
		cp := *c
		cp.ReportIDs = append([]string(nil), c.ReportIDs...)
		cp.Comments = append([]Comment(nil), c.Comments...)
		out = &cp
		return nil
	})
	return out, err
}

// clusterOfReport returns the cluster id containing reportID, or "".
func clusterOfReport(db *dbShape, reportID string) string {
	for _, c := range db.Clusters {
		for _, id := range c.ReportIDs {
			if id == reportID {
				return c.ID
			}
		}
	}
	return ""
}

// Merge creates or extends a cluster from the given report ids. Every report
// (with attachments and repro conditions) is retained untouched in the reports
// table; the cluster only references them.
func (s *Store) Merge(clusterID string, reportIDs []string, title, reason, actor string) (*Cluster, error) {
	if len(reportIDs) < 1 {
		return nil, errors.New("merge needs at least one report")
	}
	var result *Cluster
	err := s.Mutate(func(db *dbShape) error {
		for _, id := range reportIDs {
			if _, ok := db.Reports[id]; !ok {
				return fmt.Errorf("%w: report %s", ErrNotFound, id)
			}
		}
		// All reports must belong to the same cluster (or none); merging across
		// two existing clusters would silently destroy a manual decision.
		var owner string
		for _, id := range reportIDs {
			if cid := clusterOfReport(db, id); cid != "" {
				if owner != "" && owner != cid {
					return fmt.Errorf("report %s already belongs to cluster %s", id, cid)
				}
				owner = cid
			}
		}
		now := time.Now().UTC()
		var c *Cluster
		if clusterID != "" {
			c = db.Clusters[clusterID]
			if c == nil {
				return fmt.Errorf("%w: cluster %s", ErrNotFound, clusterID)
			}
		} else if owner != "" {
			c = db.Clusters[owner]
		}
		if c == nil {
			c = &Cluster{
				ID:        NewID("clu"),
				Origin:    OriginManual,
				CreatedAt: now,
			}
			db.Clusters[c.ID] = c
		}
		seen := map[string]bool{}
		for _, id := range c.ReportIDs {
			seen[id] = true
		}
		var added []string
		for _, id := range reportIDs {
			if !seen[id] {
				c.ReportIDs = append(c.ReportIDs, id)
				seen[id] = true
				added = append(added, id)
			}
		}
		c.Title = title
		if reason != "" {
			c.Reason = reason
		}
		c.UpdatedAt = now
		result = c
		s.appendAudit(db, "cluster.merge", actor, map[string]any{
			"clusterId": c.ID, "added": added, "reason": reason,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Split removes reportID from its cluster and writes a snapshot JSON file
// containing the full report so the split is independently auditable.
func (s *Store) Split(reportID, reason, actor string) (*Snapshot, error) {
	var snap *Snapshot
	err := s.Mutate(func(db *dbShape) error {
		r, ok := db.Reports[reportID]
		if !ok {
			return fmt.Errorf("%w: report %s", ErrNotFound, reportID)
		}
		cid := clusterOfReport(db, reportID)
		if cid == "" {
			return fmt.Errorf("report %s is not part of any cluster", reportID)
		}
		c := db.Clusters[cid]
		kept := c.ReportIDs[:0]
		for _, id := range c.ReportIDs {
			if id != reportID {
				kept = append(kept, id)
			}
		}
		c.ReportIDs = append([]string(nil), kept...)
		c.UpdatedAt = time.Now().UTC()
		if len(c.ReportIDs) == 0 {
			delete(db.Clusters, c.ID)
		}
		snap = &Snapshot{
			ID:        NewID("snap"),
			ClusterID: cid,
			Report:    *r,
			Reason:    reason,
			TakenAt:   time.Now().UTC(),
		}
		s.appendAudit(db, "cluster.split", actor, map[string]any{
			"clusterId": cid, "reportId": reportID, "reason": reason,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.WriteSnapshot(*snap); err != nil {
		return nil, err
	}
	return snap, nil
}

// WithdrawAttachment flags a single attachment as withdrawn. The owning report,
// its repro conditions and every other attachment remain available.
func (s *Store) WithdrawAttachment(reportID, attachmentID, actor string) error {
	return s.Mutate(func(db *dbShape) error {
		r, ok := db.Reports[reportID]
		if !ok {
			return fmt.Errorf("%w: report %s", ErrNotFound, reportID)
		}
		for i := range r.Attachments {
			if r.Attachments[i].ID == attachmentID {
				r.Attachments[i].Withdrawn = true
				s.appendAudit(db, "attachment.withdraw", actor, map[string]any{
					"reportId": reportID, "attachmentId": attachmentID,
				})
				return nil
			}
		}
		return fmt.Errorf("%w: attachment %s", ErrNotFound, attachmentID)
	})
}

// WithdrawSource flags every report (and attachment) coming from one source.
// Only that source's evidence is hidden; clusters and other reports survive.
func (s *Store) WithdrawSource(source, actor string) (int, error) {
	affected := 0
	err := s.Mutate(func(db *dbShape) error {
		for _, r := range db.Reports {
			if r.Source != source || r.Withdrawn {
				continue
			}
			r.Withdrawn = true
			for i := range r.Attachments {
				r.Attachments[i].Withdrawn = true
			}
			affected++
		}
		if affected > 0 {
			s.appendAudit(db, "source.withdraw", actor, map[string]any{
				"source": source, "reports": affected,
			})
		}
		return nil
	})
	return affected, err
}

func (s *Store) AddComment(clusterID, author, body string) (*Comment, error) {
	if body == "" {
		return nil, errors.New("comment body is empty")
	}
	comment := &Comment{ID: NewID("cmt"), Author: author, Body: body, CreatedAt: time.Now().UTC()}
	err := s.Mutate(func(db *dbShape) error {
		c, ok := db.Clusters[clusterID]
		if !ok {
			return fmt.Errorf("%w: cluster %s", ErrNotFound, clusterID)
		}
		c.Comments = append(c.Comments, *comment)
		c.UpdatedAt = time.Now().UTC()
		s.appendAudit(db, "cluster.comment", author, map[string]any{
			"clusterId": clusterID, "commentId": comment.ID,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return comment, nil
}

func (s *Store) ListAudit() ([]AuditEntry, error) {
	var out []AuditEntry
	err := s.View(func(db *dbShape) error {
		out = append(out, db.Audit...)
		return nil
	})
	return out, err
}
