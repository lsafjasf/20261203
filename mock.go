package main

func (s *Store) MockDataset() SampleFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.samples
}

type MockConflictSource struct {
	dataset SampleFile
}

func NewMockConflictSource(dataset SampleFile) *MockConflictSource {
	if dataset.Source == "" {
		dataset.Source = "local-mock"
	}
	return &MockConflictSource{dataset: dataset}
}

func (m *MockConflictSource) Dataset() SampleFile {
	return m.dataset
}

func (m *MockConflictSource) List() []ConflictSample {
	return append([]ConflictSample(nil), m.dataset.Samples...)
}

func (m *MockConflictSource) Get(id string) (ConflictSample, bool) {
	for _, sample := range m.dataset.Samples {
		if sample.ID == id {
			return sample, true
		}
	}
	return ConflictSample{}, false
}
