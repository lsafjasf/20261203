package billing

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// MockData mirrors the local mock files: provider-side daily records used as
// the reconciliation source of truth, retry fee table, and anomaly hints.
type MockData struct {
	// ProviderDaily maps billing date -> request id -> provider-recorded amount.
	ProviderDaily map[string]map[string]Money `json:"provider_daily"`
	// RetryFeeMicros maps model -> surcharge per retry.
	RetryFeeMicros map[string]Money `json:"retry_fee_micros"`
	// Anomalies maps request id -> human-readable anomaly hint.
	Anomalies map[string]string `json:"anomalies"`
}

func LoadMock(dir string) (*MockData, error) {
	m := &MockData{
		ProviderDaily:  map[string]map[string]Money{},
		RetryFeeMicros: map[string]Money{},
		Anomalies:      map[string]string{},
	}
	load := func(name string, dst any) error {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(data, dst)
	}
	if err := load("provider_daily.json", &m.ProviderDaily); err != nil {
		return nil, err
	}
	if err := load("retry_fees.json", &m.RetryFeeMicros); err != nil {
		return nil, err
	}
	if err := load("anomalies.json", &m.Anomalies); err != nil {
		return nil, err
	}
	return m, nil
}
