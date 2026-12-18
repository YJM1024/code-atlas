package app

import (
	"slices"
	"strings"
)

// ReviewItem binds a concrete statement and its evidence to one immutable
// candidate. These acknowledgements record an owner's review, not a score.
type ReviewItem struct {
	ID       string   `json:"id"`
	Claim    string   `json:"claim"`
	Text     string   `json:"text"`
	Evidence []string `json:"evidence"`
}

func reviewItems(f Fact) []ReviewItem {
	var items []ReviewItem
	for _, claim := range f.Conclusions {
		r := claim.Result
		if !r.ReviewRequired && !strings.HasSuffix(r.SummaryEvidence, "E-draft") {
			continue
		}
		add := func(position, text string, ids []string) {
			ids = slices.Clone(ids)
			slices.Sort(ids)
			item := ReviewItem{Claim: claim.ID, Text: text, Evidence: slices.Compact(ids)}
			item.ID = hash([]any{f.ID, position, item})[:24]
			items = append(items, item)
		}
		add("summary", r.Summary, []string{r.SummaryEvidence})
		for _, row := range r.Rows {
			for _, col := range r.Columns {
				ids := slices.Clone(col.Evidence)
				for _, k := range []string{"", "*", col.ID} {
					ids = append(ids, row.Evidence[k]...)
				}
				add(row.ID+"/"+col.ID, col.Title+" · "+row.Cells[col.ID], ids)
			}
		}
	}
	return items
}
func checkReview(f Fact, reviewed []string) error {
	expected := reviewItems(f)
	if hash(f.ReviewItems) != hash(expected) {
		return invalid("候选缺少匹配的逐项核对清单，请重新生成")
	}
	if len(expected) != len(reviewed) {
		return invalid("请逐项核对模型的摘要、单元格与实际证据")
	}
	remaining := map[string]bool{}
	for _, item := range expected {
		remaining[item.ID] = true
	}
	for _, key := range reviewed {
		if !remaining[key] {
			return invalid("确认项重复或来自其他版本")
		}
		delete(remaining, key)
	}
	return nil
}
