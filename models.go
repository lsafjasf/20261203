package main

import "time"

// MappingEntry maps a role through a process to a system configuration.
// An empty Config means the mapping is incomplete and produces a gap.
type MappingEntry struct {
	Role    string `json:"role"`
	Process string `json:"process"`
	Config  string `json:"config"`
	Asset   string `json:"asset"`
}

// MappingVersion is an immutable snapshot of the mapping table.
type MappingVersion struct {
	Version   int            `json:"version"`
	CreatedAt time.Time      `json:"createdAt"`
	Note      string         `json:"note"`
	Entries   []MappingEntry `json:"entries"`
}

// MappingStore is the persisted mapping document.
type MappingStore struct {
	Current  int              `json:"current"`
	Versions []MappingVersion `json:"versions"`
}

// Change is a policy/regulation change affecting a set of roles.
type Change struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"createdAt"`
}

// ImpactSource records which role/process pairs contribute to an asset.
type ImpactSource struct {
	Role    string `json:"role"`
	Process string `json:"process"`
}

// ImpactItem is one affected asset. Assets are deduplicated by config:
// several roles sharing a config yield a single item.
type ImpactItem struct {
	Key       string         `json:"key"` // stable key: changeID + config
	ChangeID  string         `json:"changeId"`
	Config    string         `json:"config"`
	Asset     string         `json:"asset"`
	Sources   []ImpactSource `json:"sources"`
	MappingV  int            `json:"mappingVersion"`
	CreatedAt time.Time      `json:"createdAt"`
}

// Gap is a missing mapping that blocks release unless confirmed as exception.
type Gap struct {
	ID          string     `json:"id"` // stable: changeID + kind + role + process
	ChangeID    string     `json:"changeId"`
	Kind        string     `json:"kind"` // role_unmapped | config_missing
	Role        string     `json:"role"`
	Process     string     `json:"process"`
	Status      string     `json:"status"` // open | confirmed_exception
	ConfirmedBy string     `json:"confirmedBy,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
}

// ManualCheck is a human check item attached to an impact item.
type ManualCheck struct {
	ID        string    `json:"id"`
	ItemKey   string    `json:"itemKey"`
	Text      string    `json:"text"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"createdAt"`
}

// NAMark marks an impact item as not applicable.
type NAMark struct {
	ItemKey   string    `json:"itemKey"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReleaseRecord audits release attempts.
type ReleaseRecord struct {
	ChangeID string    `json:"changeId"`
	At       time.Time `json:"at"`
	OK       bool      `json:"ok"`
	Blockers []string  `json:"blockers,omitempty"`
	MappingV int       `json:"mappingVersion"`
}
