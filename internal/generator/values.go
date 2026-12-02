package generator

import (
	"math/rand"

	"mockcontract/internal/contract"
)

var wordPool = []string{
	"alpha", "bravo", "charlie", "delta", "echo", "foxtrot",
	"golf", "hotel", "india", "juliet", "kilo", "lima",
}

func valueForSchema(rng *rand.Rand, seed, path string, s *contract.Schema) any {
	switch s.Type {
	case "object":
		out := map[string]any{}
		for _, f := range s.Fields {
			out[f.Name] = valueForField(seed, path+"."+f.Name, f)
		}
		return out
	case "array":
		itemRNG := pathRNG(seed, path)
		items := make([]any, 2)
		for i := range items {
			items[i] = valueForSchema(itemRNG, seed, path+"["+itoa(i)+"]", s.Items)
		}
		return items
	default:
		return scalar(pathRNG(seed, path), seed, path, s.Type, s.Enum)
	}
}

func valueForField(seed, path string, f contract.Field) any {
	switch f.Type {
	case "object":
		out := map[string]any{}
		for _, child := range f.Fields {
			out[child.Name] = valueForField(seed, path+"."+child.Name, child)
		}
		return out
	case "array":
		itemRNG := pathRNG(seed, path)
		items := make([]any, 2)
		for i := range items {
			items[i] = valueForSchema(itemRNG, seed, path+"["+itoa(i)+"]", f.Items)
		}
		return items
	default:
		return scalar(pathRNG(seed, path), seed, path, f.Type, f.Enum)
	}
}

func scalar(rng *rand.Rand, seed, path, typ string, enum []string) any {
	if len(enum) > 0 {
		return enum[rng.Intn(len(enum))]
	}
	switch typ {
	case "string":
		return stringValue(rng, path)
	case "integer":
		return rng.Intn(10000)
	case "number":
		return float64(rng.Intn(100000)) / 100
	case "boolean":
		return rng.Intn(2) == 0
	default:
		return nil
	}
}

func stringValue(rng *rand.Rand, path string) string {
	first := wordPool[rng.Intn(len(wordPool))]
	second := wordPool[rng.Intn(len(wordPool))]
	return first + "-" + second + "-" + itoa(rng.Intn(999))
}
