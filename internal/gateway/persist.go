package gateway

import (
	"path/filepath"

	"modelgateway/internal/model"
)

func (e *Engine) persist(record *model.Record) error {
	_, err := e.store.WriteRecord(record)
	return err
}

// persistWithManual writes the JSON record first, then the manual queue entry
// referencing that exact file. Record writing always happens, even if the
// queue update fails, because the original error and chain must not be lost.
func (e *Engine) persistWithManual(record *model.Record, reason string) error {
	path, err := e.store.WriteRecord(record)
	if err != nil {
		return err
	}
	item := model.ManualItem{
		RequestID:   record.Request.ID,
		Category:    record.FinalCategory,
		RetrySafety: record.RetrySafety,
		Reason:      record.Attempts[len(record.Attempts)-1].Classification.Reason,
		Disposition: record.Disposition,
		RecordFile:  filepath.Base(path),
		QueuedAt:    timeNow(),
	}
	if err := e.store.EnqueueManual(item); err != nil {
		return err
	}
	return nil
}
