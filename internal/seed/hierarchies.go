package seed

type regionNode struct {
	name      string
	provinces []provinceNode
}

type provinceNode struct {
	name   string
	cities []string
}

var regionTree = []regionNode{
	{name: "华东", provinces: []provinceNode{
		{name: "浙江", cities: []string{"杭州", "宁波"}},
		{name: "江苏", cities: []string{"南京", "苏州"}},
	}},
	{name: "华南", provinces: []provinceNode{
		{name: "广东", cities: []string{"广州", "深圳"}},
		{name: "福建", cities: []string{"厦门", "福州"}},
	}},
	{name: "华北", provinces: []provinceNode{
		{name: "北京", cities: []string{"北京"}},
		{name: "山东", cities: []string{"济南", "青岛"}},
	}},
	{name: "西南", provinces: []provinceNode{
		{name: "四川", cities: []string{"成都"}},
		{name: "重庆", cities: []string{"重庆"}},
	}},
}

var districts = []string{"核心商圈", "次核心商圈", "社区商圈"}

type channelNode struct {
	name     string
	channels []string
}

var channelTree = []channelNode{
	{name: "线上", channels: []string{"平台A", "平台B"}},
	{name: "线下", channels: []string{"直营店", "经销"}},
}

var channelSlots = []string{"首页", "搜索", "直播"}

type productNode struct {
	name string
	suns []string
}

var productTree = []productNode{
	{name: "家电", suns: []string{"冰箱", "洗衣机"}},
	{name: "食品", suns: []string{"饮料", "零食"}},
	{name: "个护", suns: []string{"洗护", "美妆"}},
}

var productSkus = []string{"A-100", "A-200"}
var productSpecs = []string{"标准装", "家庭装", "礼盒装"}

func regionPaths() [][]string {
	var paths [][]string
	for _, region := range regionTree {
		for _, province := range region.provinces {
			for _, city := range province.cities {
				for _, district := range districts {
					paths = append(paths, []string{region.name, province.name, city, district})
				}
			}
		}
	}
	return paths
}

func channelPaths() [][]string {
	var paths [][]string
	for _, channel := range channelTree {
		for _, name := range channel.channels {
			for _, slot := range channelSlots {
				paths = append(paths, []string{channel.name, name, slot})
			}
		}
	}
	return paths
}

func productPaths() [][]string {
	var paths [][]string
	for _, product := range productTree {
		for _, sub := range product.suns {
			for _, sku := range productSkus {
				for _, spec := range productSpecs {
					paths = append(paths, []string{product.name, sub, sku, spec})
				}
			}
		}
	}
	return paths
}

func datePath(week int) []string {
	return []string{
		"2025",
		"2025-Q" + itoa(week/13+1),
		"2025-" + pad2(week*12/52+1),
		"2025-W" + pad2(week+1),
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return itoa(n)
}
