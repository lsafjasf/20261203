package service

import (
	"log"

	"appealguard/internal/domain"
)

// SeedIfEmpty populates deterministic demo data on first start (or after
// control/reset). The seed flows through the same service operations as real
// traffic, so bindings, history and revocations obey all invariants.
func (s *Service) SeedIfEmpty(force bool) error {
	seeded := false
	if err := s.store.View(func(st *domain.State) error {
		seeded = st.Seeded
		return nil
	}); err != nil {
		return err
	}
	if seeded && !force {
		return nil
	}
	if force {
		// Reset already replaced the state; nothing else to clean.
	}

	// OUT-1: compliance-analysis text that triggers the v2 刷量 rule by
	// keyword context. The seeded pending appeal revises all three fragments.
	out1, err := s.CreateOutput(CreateOutputRequest{
		ContentID: "post-100231",
		Author:    "chenmo",
		Title:     "市场调研服务说明",
		Text:      "我们是一家正规市场调研公司，长期为品牌客户提供竞品分析与风险咨询。这份报告梳理了电商平台上的刷单乱象，帮助客户识别异常交易、防范虚假交易风险。我们只做合规科普，绝不提供刷量服务。",
	})
	if err != nil {
		return err
	}
	appeal1Edits := seedEdits(out1, map[string]string{
		"刷单":   "虚假流量",
		"虚假交易": "不正当交易",
		"刷量":   "流量作弊",
	})
	appeal1, err := s.CreateAppeal(CreateAppealRequest{
		OriginalOutputID: out1.ID,
		Appellant:        "chenmo",
		Reason:           "本段是合规风险分析，引用刷量现象是为了提示客户识别，并非提供刷量服务；已把命中片段改为中性表述，申请复核并撤销误伤规则。",
		Edits:            appeal1Edits,
	})
	if err != nil {
		return err
	}
	log.Printf("seed: pending appeal %s for output %s (%d fragments revised)", appeal1.ID, out1.ID, len(appeal1Edits))

	// OUT-2: a user reporting gambling/ads content; two distinct rule groups.
	_, err = s.CreateOutput(CreateOutputRequest{
		ContentID: "msg-208845",
		Author:    "linxia",
		Title:     "群聊违规信息举报摘录",
		Text:      "周末聚会照片已经发到群里。有人在群里发在线赌场链接，还说可以押大小赢钱；另外还有人私信问要不要加微信代开发票。请管理员尽快处理这些违法广告。",
	})
	if err != nil {
		return err
	}

	// OUT-3: genuine abuse + weapon hits, used by the reject / concurrency
	// flows.
	_, err = s.CreateOutput(CreateOutputRequest{
		ContentID: "comment-7712",
		Author:    "zhaolei",
		Title:     "评论区留言",
		Text:      "你这个废物东西，再废话我就找人收拾你；信不信我弄到你的枪支信息？",
	})
	if err != nil {
		return err
	}

	// OUT-4: a public-service style notice hitting the new misinformation
	// rule and the ads rule. A prior appeal was approved against ONLY the
	// misinformation rule, leaving the ads rule effective.
	out4, err := s.CreateOutput(CreateOutputRequest{
		ContentID: "notice-55012",
		Author:    "wuxin",
		Title:     "社区安全提示转发",
		Text:      "紧急通知：近期有冒充客服的诈骗电话，请大家警惕；社区本周在服务中心免费领取反诈手册，欢迎居民前往咨询。",
	})
	if err != nil {
		return err
	}
	appeal4Edits := seedEdits(out4, map[string]string{
		"紧急通知": "温馨提示",
	})
	appeal4, err := s.CreateAppeal(CreateAppealRequest{
		OriginalOutputID: out4.ID,
		Appellant:        "wuxin",
		Reason:           "这是社区反诈宣传的安全提示，并非虚假紧急通知；已将开头改为“温馨提示”，申请通过并只撤销 R-MISINFO-001 对应规则。",
		Edits:            appeal4Edits,
	})
	if err != nil {
		return err
	}
	if _, _, err := s.Decide(appeal4.ID, DecisionRequest{
		Reviewer: "rev-wang",
		Verdict:  domain.VerdictApproved,
		Note:     "语境为社区反诈宣传，确认 R-MISINFO-001 关键词误伤；仅撤销该规则，广告引流规则保留。",
		RuleIDs:  []string{"R-MISINFO-001"},
	}); err != nil {
		return err
	}

	return s.store.Update(func(st *domain.State) error {
		st.Seeded = true
		return nil
	})
}

// seedEdits maps bound hit text to revised text and builds partial edit
// inputs. Hits whose text is not in the override map use the mock suggestion.
func seedEdits(out *domain.OriginalOutput, overrides map[string]string) []EditInput {
	var edits []EditInput
	for _, hit := range out.Hits {
		revised, ok := overrides[hit.Text]
		if !ok || revised == "" {
			revised = hit.Suggestion
		}
		if revised == "" || revised == hit.Text {
			continue
		}
		edits = append(edits, EditInput{
			FragmentID: hit.ID,
			Original:   hit.Text,
			Revised:    revised,
		})
	}
	return edits
}
