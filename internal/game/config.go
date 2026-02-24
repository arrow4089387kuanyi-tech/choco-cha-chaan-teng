package game

// RoomLevel 定義場地等級屬性（茶餐廳菜單分層）
type RoomLevel struct {
	Name       string  `json:"name"`
	BaseScore  float64 `json:"base_score"`
	MinBalance float64 `json:"min_balance"`
	Rake       float64 `json:"rake"` // 清潔費（平台抽水）
}

// GameConfig 核心遊戲配置：依遊戲模式分為 5 個場地等級
var GameConfig = map[string][]RoomLevel{
	"hk": {
		{Name: "散座", BaseScore: 1, MinBalance: 20, Rake: 0.03},
		{Name: "卡位", BaseScore: 10, MinBalance: 200, Rake: 0.03},
		{Name: "雅座", BaseScore: 50, MinBalance: 1000, Rake: 0.03},
		{Name: "貴賓房", BaseScore: 200, MinBalance: 4000, Rake: 0.03},
		{Name: "至尊廳", BaseScore: 1000, MinBalance: 20000, Rake: 0.03},
	},
	"sichuan": {
		{Name: "散座", BaseScore: 1, MinBalance: 30, Rake: 0.05},
		{Name: "卡位", BaseScore: 5, MinBalance: 300, Rake: 0.05},
		{Name: "雅座", BaseScore: 25, MinBalance: 1500, Rake: 0.05},
		{Name: "貴賓房", BaseScore: 100, MinBalance: 6000, Rake: 0.05},
		{Name: "至尊廳", BaseScore: 500, MinBalance: 30000, Rake: 0.05},
	},
	"tw": {
		{Name: "散座", BaseScore: 1, MinBalance: 20, Rake: 0.08},
		{Name: "卡位", BaseScore: 10, MinBalance: 200, Rake: 0.08},
		{Name: "雅座", BaseScore: 50, MinBalance: 1000, Rake: 0.08},
		{Name: "貴賓房", BaseScore: 200, MinBalance: 4000, Rake: 0.08},
		{Name: "至尊廳", BaseScore: 1000, MinBalance: 20000, Rake: 0.08},
	},
}
