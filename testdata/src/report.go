package report

import "fmt"

type Row struct {
	Name  string
	Value int
}

func Render(rows []Row) string {
	output := ""
	for _, row := range rows {
		output += fmt.Sprintf("%s=%d\n", row.Name, row.Value)
	}
	return output
}

func Find(rows []Row, name string) *Row {
	for i := range rows {
		if rows[i].Name == name {
			return &rows[i]
		}
	}
	return nil
}

// trivial change Thu Dec  3 02:09:00 CST 2026
