// Package mock 提供全部本地 mock 数据：渠道目录、活动目标、
// 素材/审批/发送建议，以及模拟外部渠道网关。不发起任何真实网络请求。
package mock

// Channel 描述一个外部投放渠道及其备用渠道。
type Channel struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Kind             string `json:"kind"`
	Backup           string `json:"backup"`
	Color            string `json:"color"`
	Owner            string `json:"owner"`
	Team             string `json:"team"`
	DefaultDelayDays int    `json:"defaultDelayDays"`
	Desc             string `json:"desc"`
}

// Goal 活动目标及其默认策略标签。
type Goal struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// Channels 本地 mock 渠道目录。
var Channels = []Channel{
	{ID: "sms", Name: "短信营销", Kind: "sms", Backup: "push", Color: "#e8590c", Owner: "周婷", Team: "渠道运营团队", DefaultDelayDays: 0, Desc: "触达率高，适合验证码与促销短链"},
	{ID: "wechat", Name: "微信公众号", Kind: "oa", Backup: "sms", Color: "#0ca678", Owner: "陈默", Team: "渠道运营团队", DefaultDelayDays: 1, Desc: "图文推送，适合深度内容与会员通知"},
	{ID: "email", Name: "邮件 EDM", Kind: "email", Backup: "wechat", Color: "#1971c2", Owner: "李楠", Team: "渠道运营团队", DefaultDelayDays: 0, Desc: "适合长文案、优惠券与报表类内容"},
	{ID: "douyin", Name: "抖音信息流", Kind: "video", Backup: "xiaohongshu", Color: "#212529", Owner: "赵启", Team: "渠道运营团队", DefaultDelayDays: 2, Desc: "短视频素材，需提前过审与排期"},
	{ID: "xiaohongshu", Name: "小红书种草", Kind: "rednote", Backup: "douyin", Color: "#e64980", Owner: "孙悦", Team: "渠道运营团队", DefaultDelayDays: 1, Desc: "笔记种草，适合女性与生活方式人群"},
	{ID: "push", Name: "站内推送", Kind: "push", Backup: "sms", Color: "#7048e8", Owner: "何军", Team: "渠道运营团队", DefaultDelayDays: 0, Desc: "App/站内消息，成本低、可高频触达"},
}

// Goals 运营可选择的活动目标。
var Goals = []Goal{
	{ID: "acquisition", Label: "拉新获客", Desc: "以新用户注册与首单为核心指标"},
	{ID: "conversion", Label: "转化成交", Desc: "以 GMV、下单转化率为核心指标"},
	{ID: "brand", Label: "品牌曝光", Desc: "以曝光量、互动率为核心指标"},
	{ID: "retention", Label: "复购留存", Desc: "以老客复购、会员活跃为核心指标"},
}

// Teams 任务生成使用的团队与负责人名册。
const (
	TeamData        = "数据团队"
	TeamDesign      = "设计团队"
	TeamCompliance  = "合规审批团队"
	TeamChannel     = "渠道运营团队"
	TeamQA          = "质检团队"
	OwnerData       = "方舟"
	OwnerDesign     = "林晓"
	OwnerCompliance = "王敏"
	OwnerQA         = "郑凯"
	OwnerOps        = "苏晴"
)

// ChannelByID 按 ID 查找渠道。
func ChannelByID(id string) (Channel, bool) {
	for _, ch := range Channels {
		if ch.ID == id {
			return ch, true
		}
	}
	return Channel{}, false
}

// GoalLabel 返回目标中文名，未知时回退原值。
func GoalLabel(goalID string) string {
	for _, g := range Goals {
		if g.ID == goalID {
			return g.Label
		}
	}
	return goalID
}

// NormalizeChannels 过滤非法渠道并保持去重与目录顺序。
func NormalizeChannels(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := ChannelByID(id); !ok || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
