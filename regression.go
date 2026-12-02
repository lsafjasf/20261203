package main

import "time"

const RegressionPassThreshold = 0.42

type RegressionRunner struct {
	mock *MockResponder
	now  func() time.Time
}

func NewRegressionRunner() *RegressionRunner {
	return &RegressionRunner{
		mock: NewMockResponder(),
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (r *RegressionRunner) Run(item SnapshotSample) RegressionResult {
	request := MockRequest{
		SampleID:        item.ID,
		Prompt:          item.Prompt,
		ReferenceAnswer: item.ReferenceAnswer,
		Action:          item.Action,
	}
	response := r.mock.Respond(request)
	score := SimilarityScore(item.ReferenceAnswer, response.Answer)
	verdict := "needs_review"
	pass := false
	if score >= RegressionPassThreshold {
		pass = true
		verdict = "mock_response_covers_reference"
	}
	return RegressionResult{
		SampleID:    item.ID,
		Action:      item.Action,
		Request:     request,
		Response:    response,
		Score:       roundScore(score),
		Pass:        pass,
		Verdict:     verdict,
		EvaluatedAt: r.now(),
	}
}

func roundScore(score float64) float64 {
	return float64(int(score*1000+0.5)) / 1000
}

func (s *Service) RunSnapshotSample(id string) (*RegressionResult, error) {
	snapshot := s.Snapshot()
	for _, item := range snapshot.Samples {
		if item.ID == id {
			result := NewRegressionRunner().Run(item)
			return &result, nil
		}
	}
	return nil, &ConflictError{Message: "sample is not active in the evaluation snapshot; withdrawn or review-rejected samples cannot run regression"}
}

func (s *Service) RunAllSnapshot() []RegressionResult {
	snapshot := s.Snapshot()
	runner := NewRegressionRunner()
	results := make([]RegressionResult, 0, len(snapshot.Samples))
	for _, item := range snapshot.Samples {
		results = append(results, runner.Run(item))
	}
	return results
}
