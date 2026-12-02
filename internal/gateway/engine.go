package gateway

import (
	"context"

	"modelgateway/internal/classifier"
	"modelgateway/internal/model"
)

// Engine executes the classify -> retry/stop policy for one request.
type Engine struct {
	client *Client
	store  *Store
	cfg    Config
}

// NewEngine wires the client, store and policy config together.
func NewEngine(client *Client, store *Store, cfg Config) *Engine {
	return &Engine{client: client, store: store, cfg: cfg}
}

// Execute runs the full retry policy and returns the persisted record. The
// returned error is reserved for infrastructure failures (e.g. disk writes);
// every upstream outcome is represented inside the record instead.
func (e *Engine) Execute(parent context.Context, req model.Request) (*model.Record, error) {
	ctx, cancel := context.WithTimeout(parent, e.cfg.OverallTimeout)
	defer cancel()

	record := &model.Record{
		Request:   req,
		Attempts:  []model.Attempt{},
		StartedAt: timeNow(),
	}

	var accepted *model.Envelope

	for seq := 1; seq <= e.cfg.MaxAttempts; seq++ {
		started := timeNow()
		result := e.client.Call(ctx, req)
		classification := classifier.Classify(req, result.Evidence)
		latency := timeNow().Sub(started)

		attempt := model.Attempt{
			Seq:                 seq,
			StartedAt:           started,
			LatencyMS:           latency.Milliseconds(),
			Evidence:            result.Evidence,
			Classification:      classification,
			UpstreamEnvelopeRaw: result.RawBody,
		}

		link := model.ChainLink{
			Seq:      seq,
			Scenario: req.Scenario,
			Category: classification.Category,
		}

		isFinalAttempt := seq == e.cfg.MaxAttempts

		switch {
		case classification.Category == model.CategoryOK:
			// Only an OK-classified envelope, bound to this exact request
			// version, may become the final response.
			attempt.Action = "accept"
			link.Action = "accept"
			accepted = result.Envelope

		case classification.RetrySafe == model.RetrySafe && !isFinalAttempt:
			attempt.Action = "retry"
			link.Action = "retry"
			link.Note = classification.Reason

		case classification.RetrySafe == model.RetrySafe && isFinalAttempt:
			attempt.Action = "stop"
			link.Action = "stop"
			link.Note = "可重试错误但重试次数已耗尽"

		default:
			// Retry-unsafe, including unknown: stop immediately for humans.
			attempt.Action = "stop"
			link.Action = "stop"
			link.Note = classification.Reason
		}

		record.Attempts = append(record.Attempts, attempt)

		// A response that never reaches OK is never the final response, but
		// stale/version-mismatch bodies are explicitly marked in the chain so
		// recovery can never silently reuse them.
		if classification.Category == model.CategoryStructure {
			link.ResponseVersion = result.Evidence.EnvelopeVersion
			link.DiscardedAsStale = true
		}
		record.DegradationChain = append(record.DegradationChain, link)

		if seq == 1 && classification.Category != model.CategoryOK {
			first := attempt
			record.OriginalError = &first
		}

		if attempt.Action == "accept" {
			e.finalize(record, classification, accepted, false, "", "")
			return record, e.persist(record)
		}
		if attempt.Action == "stop" {
			manualReason := manualReasonFor(classification, isFinalAttempt)
			e.finalize(record, classification, nil, true, manualReason, "")
			return record, e.persistWithManual(record, manualReason)
		}

		if wait := e.backoff(seq, classification); wait > 0 {
			if !e.wait(ctx, wait) {
				// Parent/overall deadline expired while backing off.
				timeoutClass := model.Classification{
					Category:  model.CategoryTimeout,
					RetrySafe: model.RetrySafety[model.CategoryTimeout],
					Reason:    "整体请求截止时间在退避等待期间到期",
				}
				e.finalize(record, timeoutClass, nil, true, model.ManualReasonExhausted, "")
				return record, e.persistWithManual(record, model.ManualReasonExhausted)
			}
		}
	}

	// Defensive fallback: the loop should always return explicitly above.
	unknown := model.Classification{
		Category:  model.CategoryUnknown,
		RetrySafe: model.RetrySafety[model.CategoryUnknown],
		Reason:    "重试策略未产生任何终结动作",
	}
	e.finalize(record, unknown, nil, true, model.ManualReasonUnknown, "")
	return record, e.persistWithManual(record, model.ManualReasonUnknown)
}

func manualReasonFor(c model.Classification, finalAttempt bool) string {
	switch {
	case c.Category == model.CategoryUnknown:
		return model.ManualReasonUnknown
	case c.RetrySafe == model.RetryUnsafe:
		return model.ManualReasonUnsafe
	case finalAttempt:
		return model.ManualReasonExhausted
	default:
		return model.ManualReasonUnsafe
	}
}

// finalize fixes the single final category and the disposition. It is the
// only place allowed to set FinalCategory, guaranteeing one category per
// request even after many attempts.
func (e *Engine) finalize(record *model.Record, last model.Classification,
	finalResponse *model.Envelope, needsManual bool, manualReason, disposition string) {
	record.FinalCategory = last.Category
	record.RetrySafety = last.RetrySafe
	record.FinalResponse = finalResponse
	record.NeedsManual = needsManual
	record.ManualReason = manualReason
	record.FinishedAt = timeNow()

	switch {
	case disposition != "":
		record.Disposition = disposition
	case last.Category == model.CategoryOK && len(record.Attempts) == 1:
		record.Disposition = model.DispositionSucceeded
	case last.Category == model.CategoryOK:
		record.Disposition = model.DispositionRetriedOK
	case needsManual:
		record.Disposition = model.DispositionManual
	default:
		record.Disposition = model.DispositionStopped
	}
}
