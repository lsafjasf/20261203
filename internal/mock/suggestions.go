package mock

import (
	"fmt"

	"campaignboard/internal/domain"
)

// CreativeSuggestion 返回某目标 + 渠道的本地 mock 素材建议。
func CreativeSuggestion(goalID, channelID string) *domain.Suggestion {
	goal := GoalLabel(goalID)
	ch, _ := ChannelByID(channelID)
	s := &domain.Suggestion{Type: domain.KindCreative}
	switch channelID {
	case "sms":
		s.Title = fmt.Sprintf("【%s】%s 促销短信文案", goal, ch.Name)
		s.Copy = "【会员优选】限时 48 小时，新人专享 8 折券已到账，点击短链立即领取→ x.cn/a1b2（退订回 T）"
		s.Spec = "70 字以内纯文本 + 1 条短链；签名【会员优选】；需含退订方式"
		s.Extra = map[string]string{"format": "text", "length": "≤70字", "cta": "领取优惠券"}
	case "wechat":
		s.Title = fmt.Sprintf("【%s】公众号图文选题", goal)
		s.Copy = "标题：《这周的羊毛，请查收｜新人礼包 + 会员日双倍积分》；首图 900×383，正文 800-1200 字，内嵌 2 个领券卡片"
		s.Spec = "封面 900×383 JPG；正文配图 3 张（1080×720）；原创声明 + 底部二维码"
		s.Extra = map[string]string{"format": "article", "cover": "900x383", "cta": "阅读原文领券"}
	case "email":
		s.Title = fmt.Sprintf("【%s】EDM 邮件模板", goal)
		s.Copy = "主题：您的专属福利已就绪，请查收｜正文：模块化布局，顶部横幅 + 3 档优惠卡片 + 底部退订与隐私说明"
		s.Spec = "HTML + 纯文本双版本；宽度 600px；图片总大小 < 500KB；含 List-Unsubscribe 头"
		s.Extra = map[string]string{"format": "html", "width": "600px", "cta": "立即查看"}
	case "douyin":
		s.Title = fmt.Sprintf("【%s】15 秒信息流短视频脚本", goal)
		s.Copy = "0-3s 痛点钩子（价格对比）→ 4-10s 产品/权益演示 → 11-15s 口播 CTA「点下方链接抢券」；字幕加粗，前 3 秒必须出现利益点"
		s.Spec = "1080×1920 MP4，时长 15-30s，≤20MB；带字幕；落地页链接需提前报备"
		s.Extra = map[string]string{"format": "video", "ratio": "9:16", "duration": "15-30s"}
	case "xiaohongshu":
		s.Title = fmt.Sprintf("【%s】小红书种草笔记", goal)
		s.Copy = "标题：姐妹们冲！这个羊毛我先薅为敬；正文 300-500 字真实体验口吻，分段 + emoji，结尾引导评论区领攻略；配图 6 张"
		s.Spec = "封面 3:4（1242×1660）；配图 6 张；正文无外链，话题 #好物分享 #限时福利"
		s.Extra = map[string]string{"format": "note", "ratio": "3:4", "tags": "#好物分享 #限时福利"}
	default: // push
		s.Title = fmt.Sprintf("【%s】站内推送文案", goal)
		s.Copy = "推送标题：您有一张 8 折券即将过期；正文：限时 48 小时，点击直达活动会场"
		s.Spec = "标题 ≤ 20 字，正文 ≤ 40 字；深链跳转活动会场；支持一键关闭"
		s.Extra = map[string]string{"format": "push", "titleLimit": "20字", "cta": "去看看"}
	}
	return s
}

// ApprovalSuggestion 返回本地 mock 审批建议（审批人、清单、风险、SLA）。
func ApprovalSuggestion(goalID, channelID string) *domain.Suggestion {
	ch, _ := ChannelByID(channelID)
	risk := "低"
	switch channelID {
	case "sms":
		risk = "中：涉及营销短信合规签名与退订"
	case "douyin":
		risk = "中高：广告素材需平台审核 + 法务确认价格表述"
	case "wechat":
		risk = "中：公众号内容需核对广告法极限词"
	case "xiaohongshu":
		risk = "中：种草内容需标注商业合作"
	}
	return &domain.Suggestion{
		Type:     domain.KindApproval,
		Approver: OwnerCompliance + "（合规审批团队）",
		SLAHours: 24,
		Risk:     risk,
		Checklist: []string{
			"活动目标与优惠力度已与运营方案一致",
			"文案无《广告法》极限词（最、第一、国家级等）",
			"渠道资质、签名 / 账号主体有效",
			"退订方式、隐私政策与用户授权链路完整",
			fmt.Sprintf("%s素材规格符合渠道要求（%s）", ch.Name, channelSpecHint(channelID)),
		},
		Extra: map[string]string{"approvalFlow": "素材提交 → 合规初审 → 法务复核（高风险）→ 批准发送"},
	}
}

// SendSuggestion 返回本地 mock 发送策略建议。
func SendSuggestion(goalID, channelID string) *domain.Suggestion {
	goal := GoalLabel(goalID)
	ch, _ := ChannelByID(channelID)
	s := &domain.Suggestion{Type: domain.KindSend}
	switch channelID {
	case "sms":
		s.BestTime = "工作日 10:00-11:00 或 19:00-20:30"
		s.Segment = "近 90 天活跃且有手机号授权的用户；剔除退订与黑名单"
		s.Reach = "约 12.8 万（mock）"
		s.Copy = "分批发送，每批 2 万，间隔 10 分钟；监控回执与短链点击"
	case "wechat":
		s.BestTime = "周二/周四 19:30-21:00"
		s.Segment = "公众号关注用户 + 标签「促销敏感」人群"
		s.Reach = "约 6.4 万（mock）"
		s.Copy = "群发 1 次/天限额；推送后 30 分钟内监测阅读与取关率"
	case "email":
		s.BestTime = "周二至周四 09:30-10:30"
		s.Segment = "过去 180 天有打开记录的会员"
		s.Reach = "约 4.2 万（mock）"
		s.Copy = "先发 5% 小流量测主题，2 小时后按打开率选优全量"
	case "douyin":
		s.BestTime = "周五 18:00-22:00 或周末 12:00-14:00"
		s.Segment = fmt.Sprintf("基于「%s」目标的 lookalike 人群 + 兴趣定向", goal)
		s.Reach = "预估曝光 80 万+（mock）"
		s.Copy = "先小预算跑 2 小时看 CTR，高于 2.5% 再加预算；准备 2 版素材 A/B"
	case "xiaohongshu":
		s.BestTime = "周一至周日 12:00-13:00 或 20:00-22:00"
		s.Segment = "美妆/生活方式兴趣人群 + 竞品互动用户"
		s.Reach = "预估曝光 35 万（mock）"
		s.Copy = "笔记发布后 1 小时内引导 20 条真实互动，观察搜索排名"
	default:
		s.BestTime = "每日 09:00、12:00、20:00 三个高峰前 10 分钟"
		s.Segment = "App 活跃用户按活跃度分层，避免单日多次打扰"
		s.Reach = "约 20 万（mock）"
		s.Copy = "同一用户 24 小时内最多 1 条；深链直达活动页"
	}
	s.Title = fmt.Sprintf("%s · %s 发送策略", goal, ch.Name)
	s.Spec = fmt.Sprintf("备用渠道：%s（主渠道失败时可改道补偿）", backupName(channelID))
	return s
}

func channelSpecHint(id string) string {
	if ch, ok := ChannelByID(id); ok {
		return ch.Desc
	}
	return ""
}

func backupName(id string) string {
	if ch, ok := ChannelByID(id); ok {
		if b, ok2 := ChannelByID(ch.Backup); ok2 {
			return b.Name
		}
	}
	return "站内推送"
}

// CheckChecklist 返回投放检查任务的静态检查项（非 mock 建议范畴，仅生成用）。
func CheckChecklist(channelID string) []string {
	ch, _ := ChannelByID(channelID)
	return []string{
		fmt.Sprintf("%s 实际送达量 / 回执成功率核对", ch.Name),
		"落地页链接可用、优惠规则与活动配置一致",
		"核心指标埋点（曝光/点击/转化）上报正常",
		"异常订单与客诉监控已开启",
	}
}
