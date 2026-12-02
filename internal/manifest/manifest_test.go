package manifest

import "testing"

func TestFingerprintChangesWithPinnedComponents(t *testing.T) {
	base := &Manifest{
		ScenarioID: "s",
		Prompt:     Component{Name: "prompt", Version: "v1", Content: "a"},
		Model:      Component{Name: "model", Version: "v1", Content: "b"},
		Retrieval:  Component{Name: "retrieval", Version: "v1", Content: "c"},
		Samples:    SampleSet{Version: "set-1", Cases: []SampleCase{{ID: "1", Input: "i", Expected: "e"}}},
		Threshold:  Threshold{MinSamples: 10, MaxDefectRate: 0.3, MaxDefectDelta: 0.05, SignificanceZ: 1.96, PassVersion: 1},
	}
	original := base.Fingerprint()

	promptChanged := *base
	promptChanged.Prompt.Content = "a2"
	if promptChanged.Fingerprint() == original {
		t.Fatalf("prompt change must change fingerprint")
	}

	modelChanged := *base
	modelChanged.Model.Content = "b2"
	if modelChanged.Fingerprint() == original {
		t.Fatalf("model change must change fingerprint")
	}

	retrievalChanged := *base
	retrievalChanged.Retrieval.Content = "c2"
	if retrievalChanged.Fingerprint() == original {
		t.Fatalf("retrieval change must change fingerprint")
	}

	samplesChanged := *base
	samplesChanged.Samples.Cases = []SampleCase{{ID: "2", Input: "i2", Expected: "e2"}}
	if samplesChanged.Fingerprint() == original {
		t.Fatalf("sample set change must change fingerprint")
	}

	// A non-fingerprinted field (revision) must not alter the fingerprint.
	revisionChanged := *base
	revisionChanged.Revision = 99
	if revisionChanged.Fingerprint() != original {
		t.Fatalf("only pinned content should drive fingerprint")
	}
}

func TestValidate(t *testing.T) {
	valid := &Manifest{
		ScenarioID: "s",
		Prompt:     Component{Version: "v", Content: "p"},
		Model:      Component{Version: "v", Content: "m"},
		Retrieval:  Component{Version: "v", Content: "r"},
		Samples:    SampleSet{Cases: []SampleCase{{ID: "1"}}},
		Threshold:  Threshold{MinSamples: 1, SignificanceZ: 1.96},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid manifest: %v", err)
	}

	emptySamples := *valid
	emptySamples.Samples.Cases = nil
	if err := emptySamples.Validate(); err == nil {
		t.Fatalf("empty samples must fail validation")
	}

	duplicate := *valid
	duplicate.Samples.Cases = []SampleCase{{ID: "1"}, {ID: "1"}}
	if err := duplicate.Validate(); err == nil {
		t.Fatalf("duplicate sample ids must fail validation")
	}
}
