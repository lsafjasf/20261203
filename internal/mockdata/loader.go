package mockdata

import (
	"encoding/json"
	"fmt"
	"os"

	"specdiff/internal/model"
)

func Load(path string) (*model.Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock catalog: %w", err)
	}
	var catalog model.Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, fmt.Errorf("decode mock catalog: %w", err)
	}
	if err := validate(&catalog); err != nil {
		return nil, err
	}
	return &catalog, nil
}

func validate(catalog *model.Catalog) error {
	if len(catalog.SpecVersions) == 0 {
		return fmt.Errorf("mock catalog has no spec versions")
	}
	if len(catalog.Products) == 0 {
		return fmt.Errorf("mock catalog has no products")
	}
	specIDs := make(map[string]bool, len(catalog.SpecVersions))
	for _, spec := range catalog.SpecVersions {
		if spec.ID == "" || len(spec.Fields) == 0 {
			return fmt.Errorf("spec version requires id and fields")
		}
		if specIDs[spec.ID] {
			return fmt.Errorf("duplicate spec version %q", spec.ID)
		}
		specIDs[spec.ID] = true
	}
	for _, product := range catalog.Products {
		if product.ID == "" || product.Name == "" {
			return fmt.Errorf("product requires id and name")
		}
	}
	for _, baseline := range catalog.Baselines {
		if baseline.ID == "" || baseline.InitialSpecVersionID == "" {
			return fmt.Errorf("baseline requires id and initial spec version")
		}
		if !specIDs[baseline.InitialSpecVersionID] {
			return fmt.Errorf("baseline %q references unknown spec", baseline.ID)
		}
	}
	return nil
}
