package main

func mockSeedSource() map[string]any {
	return map[string]any{
		"full_name":         "林知夏",
		"national_id":       "310101199001011234",
		"date_of_birth":     "1990-01-01",
		"address":           "上海市浦东新区海棠路 18 号 3 栋 502",
		"city":              "上海",
		"postal_code":       "200120",
		"employment_status": "employed",
		"employer":          "本地示例科技有限公司",
		"monthly_income":    8800.0,
		"household_size":    2.0,
	}
}

func mockDemoExtras() map[string]any {
	return map[string]any{
		"email":          "demo@example.local",
		"phone":          "13800001234",
		"housing_status": "family",
		"dependents":     1.0,
	}
}

func nextMockSourceValues(current map[string]any, nextVersion int) map[string]any {
	if nextVersion%2 == 0 {
		return map[string]any{
			"address":        "上海市徐汇区云锦路 66 号 2 栋 901",
			"city":           "上海",
			"postal_code":    "200030",
			"employer":       "星河数据工作室",
			"monthly_income": 9600.0,
			"household_size": 3.0,
		}
	}
	return map[string]any{
		"address":        "杭州市余杭区文一西路 88 号 5 栋 1201",
		"city":           "杭州",
		"postal_code":    "310000",
		"employer":       "云栖本地服务社",
		"monthly_income": 10400.0,
		"household_size": 3.0,
	}
}

func cloneAnyMap(values map[string]any) map[string]any {
	cloned := make(map[string]any, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}
