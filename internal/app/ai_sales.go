package app

import (
	"strconv"
	"time"

	"licentivo-launch/internal/ai"
)

func aiSalesQuery(q SalesQuery) SalesQuery {
	if q.TimeZone == "" {
		q.TimeZone = "Asia/Shanghai"
	}
	return q
}

// Excel preserves at most 15 significant decimal digits in a numeric cell.
func aiSalesNumber(n int64) any {
	if n > 999999999999999 || n < -999999999999999 {
		return strconv.FormatInt(n, 10)
	}
	return float64(n)
}

func aiSalesWorkbook(filename string, report SalesReport) ai.OfficeInput {
	q := report.Query
	product, plan := q.ProductID, q.PlanID
	if product == "" {
		product = "全部"
	}
	if plan == "" {
		plan = "全部"
	}
	scope := ai.Sheet{Name: "统计口径", Columns: []string{"项目", "值"}, Rows: [][]any{
		{"起始日期", q.From}, {"结束日期（含）", q.To}, {"时区", q.TimeZone},
		{"环境", q.Environment}, {"币种", q.Currency}, {"金额单位", "最小货币单位"},
		{"产品筛选", product}, {"套餐筛选", plan}, {"生成时间", report.GeneratedAt.UTC().Format(time.RFC3339)},
	}}
	columns := []string{"期间", "收款", "退款", "支付撤销", "净销售额", "付款订单数", "付款客户数"}
	row := func(period string, m SalesMetrics) []any {
		return []any{period, aiSalesNumber(m.Gross), aiSalesNumber(m.Refunds), aiSalesNumber(m.Reversals), aiSalesNumber(m.Net), aiSalesNumber(int64(m.Orders)), aiSalesNumber(int64(m.Customers))}
	}
	summary := ai.Sheet{Name: "汇总", Columns: columns, Rows: [][]any{row("所选期间", report.Metrics), row("上一等长期间", report.Previous)}}
	daily := ai.Sheet{Name: "逐日明细", Columns: columns}
	for _, day := range report.Days {
		daily.Rows = append(daily.Rows, row(day.Date, day.SalesMetrics))
	}
	return ai.OfficeInput{Filename: filename, Sheets: []ai.Sheet{scope, summary, daily}}
}
