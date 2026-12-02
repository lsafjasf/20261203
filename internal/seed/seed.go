package seed

import (
	"time"

	"github.com/lsafjasf/auditserver/internal/domain"
	"github.com/lsafjasf/auditserver/internal/merge"
)

func at(day int, hour int) time.Time {
	return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC)
}

// Build 构造本地演示数据：4 个身份、9 次提交，覆盖重复身份、
// 字段冲突以及一条已确认结论（用于演示材料撤回的级联失效）。
func Build() domain.State {
	id1 := merge.NormalizeIdentity("id_card", "310101199003071234")
	id2 := merge.NormalizeIdentity("id_card", "110105199507158888")
	id3 := merge.NormalizeIdentity("phone", "138-0013-8000")
	id4 := merge.NormalizeIdentity("id_card", "440305200112240017")

	submissions := []domain.RawSubmission{
		{
			SubmissionID: "SUB-001", IdentityKey: id1, SubmittedAt: at(20, 9),
			SourceChannel: "web",
			Fields: map[string]string{
				"name": "张伟", "phone": "13800138000", "id_card": "310101199003071234",
				"email": "zhangwei@example.com", "company": "星河科技",
				"activity_level": "专业组", "address": "上海市浦东新区张江路100号",
			},
			MaterialIDs: []string{"MAT-001"},
		},
		{
			SubmissionID: "SUB-002", IdentityKey: id1, SubmittedAt: at(21, 14),
			SourceChannel: "mini_app",
			Fields: map[string]string{
				"name": "张伟", "phone": "13900139000", "id_card": "310101199003071234",
				"email": "zhangwei@example.com", "company": "星河科技股份有限公司",
				"activity_level": "专业组", "address": "上海市浦东新区张江路100号",
				"dietary": "无忌口",
			},
			MaterialIDs: []string{"MAT-002"},
		},
		{
			SubmissionID: "SUB-003", IdentityKey: id2, SubmittedAt: at(20, 10),
			SourceChannel: "web",
			Fields: map[string]string{
				"name": "李娜", "phone": "13711137000", "id_card": "110105199507158888",
				"email": "lina@example.com", "company": "朝阳实验小学",
				"activity_level": "业余组", "emergency_phone": "13522235000",
			},
			MaterialIDs: []string{"MAT-003"},
		},
		{
			SubmissionID: "SUB-004", IdentityKey: id3, SubmittedAt: at(19, 8),
			SourceChannel: "offline",
			Fields: map[string]string{
				"name": "王强", "phone": "13800138000",
				"company": "个体经营", "activity_level": "业余组",
				"address": "北京市海淀区中关村大街1号",
			},
		},
		{
			SubmissionID: "SUB-005", IdentityKey: id3, SubmittedAt: at(21, 16),
			SourceChannel: "web",
			Fields: map[string]string{
				"name": "王强", "phone": "13800138000",
				"company": "个体经营", "activity_level": "业余组",
				"address": "北京市海淀区中关村南大街9号",
			},
			MaterialIDs: []string{"MAT-004"},
		},
		{
			SubmissionID: "SUB-006", IdentityKey: id3, SubmittedAt: at(22, 11),
			SourceChannel: "mini_app",
			Fields: map[string]string{
				"name": "王强", "phone": "13800138000",
				"company": "强哥咨询工作室", "activity_level": "专业组",
				"address": "北京市海淀区中关村南大街9号",
			},
			MaterialIDs: []string{"MAT-005"},
		},
		{
			SubmissionID: "SUB-007", IdentityKey: id4, SubmittedAt: at(18, 13),
			SourceChannel: "web",
			Fields: map[string]string{
				"name": "赵敏", "phone": "13633336000", "id_card": "440305200112240017",
				"email": "zhaomin@example.com", "company": "深圳湾实验室",
				"activity_level": "专业组",
			},
			MaterialIDs: []string{"MAT-006"},
		},
		{
			SubmissionID: "SUB-008", IdentityKey: id4, SubmittedAt: at(19, 9),
			SourceChannel: "web",
			Fields: map[string]string{
				"name": "赵敏", "phone": "13633336000", "id_card": "440305200112240017",
				"email": "zhaomin@example.com", "company": "深圳湾实验室",
				"activity_level": "专业组", "dietary": "清真",
			},
		},
	}

	materials := map[string]domain.Material{
		"MAT-001": {MaterialID: "MAT-001", Title: "张伟身份证人像面", Category: "identity", UploadedBy: "张伟", UploadedAt: at(20, 9)},
		"MAT-002": {MaterialID: "MAT-002", Title: "星河科技在职证明", Category: "employment", UploadedBy: "张伟", UploadedAt: at(21, 14)},
		"MAT-003": {MaterialID: "MAT-003", Title: "李娜教师资格证", Category: "qualification", UploadedBy: "李娜", UploadedAt: at(20, 10)},
		"MAT-004": {MaterialID: "MAT-004", Title: "王强居住证", Category: "residence", UploadedBy: "王强", UploadedAt: at(21, 16)},
		"MAT-005": {MaterialID: "MAT-005", Title: "王强社保缴纳记录", Category: "insurance", UploadedBy: "王强", UploadedAt: at(22, 11)},
		"MAT-006": {MaterialID: "MAT-006", Title: "深圳湾实验室单位介绍信", Category: "employment", UploadedBy: "赵敏", UploadedAt: at(18, 13)},
	}

	state := domain.State{Submissions: submissions, Materials: materials}
	state.Applications = merge.Merge(submissions)
	seedPreReview(&state, id4)
	return state
}

// seedPreReview 给第 4 个申请预置一轮已完成审核：company 字段已确认并引用 MAT-006。
func seedPreReview(state *domain.State, identityKey string) {
	for i := range state.Applications {
		app := &state.Applications[i]
		if app.IdentityKey != identityKey {
			continue
		}
		for j := range app.Fields {
			if app.Fields[j].Key == "company" {
				app.Fields[j].Confirmed = true
				app.Fields[j].Evidence = []string{"MAT-006"}
			}
		}
		app.Conclusions = append(app.Conclusions, domain.Conclusion{
			ID: "CON-001", Field: "company", Round: 1, Reviewer: "reviewer-lin",
			At: at(23, 10), Value: "深圳湾实验室", Evidence: []string{"MAT-006"},
		})
		app.History = append(app.History, domain.FieldHistory{
			At: at(23, 10), Round: 1, Actor: "reviewer-lin", Field: "company",
			Action: "confirm", After: "深圳湾实验室", Evidence: []string{"MAT-006"},
			Note: "凭单位介绍信确认单位信息",
		})
		app.Rounds[0].Reviewer = "reviewer-lin"
		app.Rounds[0].FinishedAt = at(23, 10)
		app.Rounds[0].Decision = "need_material"
		app.Rounds[0].Note = "单位信息已确认，其余字段待下一轮审核"
		app.Rounds[0].UpdatedFields = []string{"company"}
		app.Rounds = append(app.Rounds, domain.ReviewRound{
			Round: 2, StartedAt: at(24, 9), Decision: "pending",
		})
		app.CurrentRound = 2
		app.Version = 2
	}
}
