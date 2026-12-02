package store

import "rulecraft/internal/rules"

func cloneRules(source []rules.Rule) []rules.Rule {
	result := make([]rules.Rule, len(source))
	for index, rule := range source {
		result[index] = cloneRule(rule)
	}
	return result
}

func cloneRule(rule rules.Rule) rules.Rule {
	conditions := make([]rules.Condition, len(rule.Trigger.Conditions))
	copy(conditions, rule.Trigger.Conditions)
	rule.Trigger.Conditions = conditions
	return rule
}

func cloneVersion(version rules.VersionRecord) rules.VersionRecord {
	version.Rule = cloneRule(version.Rule)
	return version
}
