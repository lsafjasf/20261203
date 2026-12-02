package service

import (
	"encoding/json"
	"sort"
	"time"

	"example.com/codexplain/internal/domain"
)

func now() time.Time {
	return time.Now().UTC()
}

func localDependencyDigest(symbol domain.Symbol, snapshot *domain.Snapshot) string {
	payload := make(map[string]string)
	if snapshot != nil {
		for _, name := range symbol.DependencyRefs {
			if dep, ok := snapshot.Dependencies.Dependencies[name]; ok {
				payload[name] = dep.Version + "|" + dep.Checksum
			}
		}
	}
	data, _ := json.Marshal(payload)
	return fingerprint(string(data))
}

func localGraphDigest(snapshot *domain.Snapshot, id string) string {
	if snapshot == nil {
		return ""
	}
	symbols := symbolMap(snapshot)
	var edges []string
	for _, edge := range snapshot.Graph.Edges {
		if edge.From != id && edge.To != id {
			continue
		}
		from, fromOK := symbols[edge.From]
		to, toOK := symbols[edge.To]
		if !fromOK || !toOK {
			continue
		}
		edges = append(edges, edge.Kind+"|"+from.ID+"|"+from.CodeDigest+"|"+
			localDependencyDigest(from, snapshot)+"|"+to.ID+"|"+to.CodeDigest+"|"+
			localDependencyDigest(to, snapshot))
	}
	sort.Strings(edges)
	own, ok := symbols[id]
	if !ok {
		return ""
	}
	return fingerprint(own.ID, own.CodeDigest, own.ShapeDigest, own.Signature, string(joinStrings(edges)))
}

func joinStrings(values []string) []byte {
	data, _ := json.Marshal(values)
	return data
}

func cacheKey(symbol domain.Symbol, snapshot *domain.Snapshot, generatorVersion string) string {
	fileVersion := domain.FileVersion{}
	if snapshot != nil {
		fileVersion = snapshot.Files[symbol.File]
	}
	depDigest := localDependencyDigest(symbol, snapshot)
	graphDigest := localGraphDigest(snapshot, symbol.ID)
	return fingerprint(
		symbol.ID, symbol.CodeDigest, fileVersion.Path,
		itoa(fileVersion.Version), fileVersion.Digest, depDigest,
		graphDigest, generatorVersion,
	)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [32]byte
	index := len(buf)
	for value > 0 {
		index--
		buf[index] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[index:])
}

func bindingFor(symbol domain.Symbol, snapshot *domain.Snapshot) domain.Binding {
	fileVersion := domain.FileVersion{}
	if snapshot != nil {
		fileVersion = snapshot.Files[symbol.File]
	}
	return domain.Binding{
		SymbolID: symbol.ID, FileVersion: fileVersion,
		DependencyDigest: localDependencyDigest(symbol, snapshot),
		GraphDigest:      localGraphDigest(snapshot, symbol.ID),
		SymbolDigest:     symbol.CodeDigest,
	}
}

func spanFor(symbol domain.Symbol) domain.Span {
	return domain.Span{File: symbol.File, StartLine: symbol.StartLine, EndLine: symbol.EndLine}
}
