package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/shun2580/factory-lens/internal/timeutil"
	"github.com/shun2580/factory-lens/schema"
)

// Markdown makes the report that a person reads from the JSON report, and from nothing else. It refuses a document that
// does not match the schema. It keeps the order of the lists as the JSON gives it (CheckOrder is what holds the JSON to
// the order of the specification), writes every time in Japan time, and reads the members in a fixed order, so that the
// same JSON always gives the same text.
func Markdown(document []byte) ([]byte, error) {
	if err := schema.Validate(document); err != nil {
		return nil, fmt.Errorf("markdown: the JSON is not a report: %w", err)
	}
	var root map[string]any
	if err := json.NewDecoder(bytes.NewReader(document)).Decode(&root); err != nil {
		return nil, err
	}
	r := &renderer{}
	r.report(root)
	return []byte(r.out.String()), nil
}

type renderer struct{ out strings.Builder }

func (r *renderer) line(format string, args ...any) {
	fmt.Fprintf(&r.out, format+"\n", args...)
}

// blank ends a paragraph: never two blank lines in a row, and none at the start.
func (r *renderer) blank() {
	if text := r.out.String(); text != "" && !strings.HasSuffix(text, "\n\n") {
		r.out.WriteString("\n")
	}
}

func (r *renderer) heading(level int, title string) {
	r.blank()
	r.line("%s %s", strings.Repeat("#", level), title)
	r.blank()
}

var timePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

func obj(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}

func items(value any) []any {
	list, _ := value.([]any)
	return list
}

func word(value any) string {
	s, _ := value.(string)
	return s
}

func count(value any) string {
	f, _ := value.(float64)
	return strconv.FormatInt(int64(f), 10)
}

func percent(value any) string {
	f, _ := value.(float64)
	return strconv.FormatFloat(math.Round(f*1000)/10, 'f', 1, 64) + "%"
}

// thresholdPercent writes a threshold without a trailing ".0".
func thresholdPercent(value any) string {
	f, _ := value.(float64)
	return strconv.FormatFloat(math.Round(f*10000)/100, 'f', -1, 64) + "%"
}

// lineEnds turns every line end of a text into a space, so that a text of the input stays on its line.
var lineEnds = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// escape writes a text of the input into a line or a cell of a table: it keeps on one line, and a character that would end the
// cell or start a code span, a link, a tag, an emphasis, a strong emphasis or a strike-through (a backtick, a bracket, an angle
// bracket, an asterisk, an underscore, a tilde) is written as itself behind a backslash. It does nothing about a mark that
// starts a block (a heading, a list, a quotation, a break, a fence, code by indent) or that ends a heading, because such a
// mark counts only at the start of a line or at the end of a heading: a text that is the first thing of a line, or that is in
// a heading, is written with code, not with escape.
func escape(text string) string {
	return strings.NewReplacer(
		"\r\n", " ", "\n", " ", "\r", " ",
		`\`, `\\`, "|", `\|`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`,
		"*", `\*`, "_", `\_`, "~", `\~`,
	).Replace(text)
}

// code writes a text of the input as one code span. The fence is one backtick longer than the longest run of backticks in the
// text, so that nothing in the text closes the span; a text that starts or ends with a backtick or a space is padded with a space
// on both sides (the reader of Markdown takes one space off each side).
func code(text string) string {
	text = lineEnds.Replace(text)
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if text != "" && (strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") || strings.HasPrefix(text, " ") || strings.HasSuffix(text, " ")) {
		text = " " + text + " "
	}
	return fence + text + fence
}

// linkTarget writes an address of the input as the target of a link: a character that would end the target, start a title or a
// tag, or break the line or the cell is written as a percent code (the address is the same address).
func linkTarget(address string) string {
	var out strings.Builder
	for _, b := range []byte(address) {
		if b <= ' ' || b == 0x7f || strings.IndexByte("()<>[]\\|\"`", b) >= 0 {
			fmt.Fprintf(&out, "%%%02X", b)
		} else {
			out.WriteByte(b)
		}
	}
	return out.String()
}

func jst(utc string) string {
	text, err := timeutil.JST(utc)
	if err != nil {
		return utc
	}
	return text
}

func duration(seconds float64) string {
	total := int64(math.Round(seconds))
	return fmt.Sprintf("%d 時間 %d 分(%d 秒)", total/3600, total%3600/60, total)
}

var (
	stageLabels = map[string]string{
		"task_description": "タスクの記述", "ai_review": "AI レビュー", "ci": "CI",
		"agent_implementation": "エージェントの実装", "other": "その他",
	}
	columnLabels = map[string]string{
		"review_rejection": "レビュー差し戻し", "ci_failure": "CI の失敗",
		"escalation": "エスカレーション", "exception_intervention": "例外の介入",
	}
	eventLabels = map[string]string{
		"review_rejection": "レビュー差し戻し", "review_cannot_decide": "判断できず", "ci_failure": "CI の失敗",
		"ci_rerun_pass": "再実行で通った回", "escalation": "エスカレーション",
		"routine_intervention": "定常の介入", "exception_intervention": "例外の介入",
	}
	reasonLabels = map[string]string{
		"unclassified_over_threshold": "未分類の割合が閾値を超えた",
		"n_below_threshold":           "件数が閾値に満たない",
		"no_events":                   "対象の出来事がない",
		"no_data":                     "表に載せるデータがない",
		"no_effective_time":           "効いた時刻がない",
	}
	sourceLabels = map[string]string{
		"recorded": "記録のとおり", "substitute": "代用(その改善 ID を持つ最後の commit の時刻)", "none": "時刻なし",
	}
	methodLabels    = map[string]string{"auto": "自動マージ", "human": "人のマージ"}
	postMergeLabels = map[string]string{"observing": "観測中", "fixed": "修正あり", "not_fixed": "修正なし"}
	markLabels      = map[string]string{"out_of_category": "区分外", "product_not_in_rules": "規則に無い製品"}
)

// label gives the words of a name of the schema. The schema holds every name to a list, so the name that is not in the map
// does not happen; it is escaped all the same, as a text of the input would be.
func label(labels map[string]string, key string) string {
	if text, ok := labels[key]; ok {
		return text
	}
	return escape(key)
}

func reasonText(value any) string {
	reason := word(value)
	return label(reasonLabels, reason) + "(" + escape(reason) + ")"
}

// cell writes one value of the report: a time in Japan time, a task as a link, a value that is not given with its reason.
func cell(value any) string {
	switch v := value.(type) {
	case string:
		if timePattern.MatchString(v) {
			return jst(v)
		}
		return escape(v)
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case map[string]any:
		if _, ok := v["issue_number"]; ok {
			return taskLink(v)
		}
		switch word(v["status"]) {
		case "missing":
			return "欠測(" + escape(word(v["reason"])) + ")"
		case "unclassified":
			return "未分類"
		case "not_required":
			return "分類不要"
		case "not_shown":
			return "出さず(" + escape(word(v["reason"])) + ")"
		}
		if name, ok := v["name"]; ok {
			return escape(word(name))
		}
		if mark, ok := v["mark"]; ok {
			return label(markLabels, word(mark))
		}
	case nil:
		return "-"
	}
	return "-"
}

func taskLink(ref map[string]any) string {
	return fmt.Sprintf("[%s#%s](%s)", escape(word(ref["repository"])), count(ref["issue_number"]), linkTarget(word(ref["url"])))
}

func (r *renderer) table(headers []string, rows [][]string) {
	r.line("| %s |", strings.Join(headers, " | "))
	r.line("|%s", strings.Repeat(" --- |", len(headers)))
	for _, row := range rows {
		r.line("| %s |", strings.Join(row, " | "))
	}
	r.blank()
}

func (r *renderer) report(root map[string]any) {
	r.line("# ファクトリー稼働ログ分析レポート")
	r.conditions(obj(root["run"]))
	r.classification(root)

	tables := obj(root["tables"])
	r.stages(obj(tables["stages"]))
	r.cross(obj(tables["cause_by_detected"]))
	r.cannotDecide(obj(tables["review_cannot_decide"]))
	r.kinds(obj(tables["intervention_kinds"]))
	r.leadTime(obj(tables["lead_time"]))
	r.reruns(obj(tables["ci_rerun_passes"]))
	r.postMerge(obj(tables["post_merge_fixes"]))
	r.merges(items(root["tasks"]))
	r.comparisons(obj(root["comparisons"]))
	r.events(items(root["events"]))
	r.tasks(items(root["tasks"]))
}

func (r *renderer) conditions(run map[string]any) {
	r.heading(2, "実行の条件")
	inputs := obj(run["inputs"])
	for _, entry := range []struct{ key, name string }{
		{"measurement", "計測 JSON"}, {"ledger", "手動分類台帳"}, {"escalations", "エスカレーション記録"}, {"improvements", "改善記録"},
	} {
		input := obj(inputs[entry.key])
		r.line("- %s: %s(schema_version %s)", entry.name, code(word(input["path"])), escape(word(input["schema_version"])))
	}
	r.line("- ファクトリーの git 履歴: %s", code(word(obj(inputs["factory_history"])["path"])))
	thresholds := obj(run["thresholds"])
	r.line("- 数え方の規則の版: %s", code(word(run["counting_rules_version"])))
	r.line("- 閾値: 未分類の割合が %s を超えたら比率を出さない。前後比較は各側 %s 件以上のときだけ表にする", thresholdPercent(thresholds["unclassified_ratio"]), count(thresholds["min_tasks_per_side"]))
	r.line("- 計測対象期間: %s 以降(終わりは決めない)", jst(word(obj(run["period"])["start"])))
	r.line("- マージ後の 30 日の観測の基準時刻: %s", jst(word(run["observed_as_of"])))
	r.line("- 時刻は日本時間で表示する(JSON は UTC)")
}

// noFigures says that the report holds no count: every table is not shown for want of data.
func noFigures(root map[string]any) bool {
	tables := obj(root["tables"])
	for _, name := range []string{"stages", "cause_by_detected", "review_cannot_decide", "intervention_kinds", "lead_time", "ci_rerun_passes", "post_merge_fixes"} {
		if t := obj(tables[name]); word(t["status"]) != "not_shown" || word(t["reason"]) != NoData {
			return false
		}
	}
	c := obj(root["comparisons"])
	return word(c["status"]) == "not_shown" && word(c["reason"]) == NoData
}

func (r *renderer) classification(root map[string]any) {
	c := obj(root["classification"])
	r.heading(2, "分類と欠測・未分類・除外")
	if noFigures(root) {
		r.line("> 注意: どの表も出していない(理由は no_data)。この版のツールは入力を読んで検査し、表の枠を出すだけで、集計はまだ行わない。下の件数の 0 は、集計していないことを表し、件数が 0 件という意味ではない。")
		r.blank()
	}
	r.line("- 原因工程の分類が必要な出来事: %s 件", count(c["needing_classification"]))
	r.line("- 未分類: %s 件", count(c["unclassified"]))
	if ratio, ok := c["unclassified_ratio"].(float64); ok {
		r.line("- 未分類の割合: %s", percent(ratio))
	} else {
		r.line("- 未分類の割合: 出さなかった。理由: %s", reasonText(obj(c["unclassified_ratio"])["reason"]))
	}
	r.line("- 未分類の割合が閾値を超えたか: %s", map[bool]string{true: "超えた", false: "超えていない"}[c["over_threshold"] == true])
	r.line("- 除外したタスク: %d 件", len(items(root["exclusions"])))
	r.line("- 欠測の記録: %d 件", len(items(root["missing"])))

	r.heading(3, "除外したタスク")
	var rows [][]string
	for _, e := range items(root["exclusions"]) {
		rows = append(rows, []string{cell(obj(e)["task"]), escape(word(obj(e)["reason"]))})
	}
	if rows == nil {
		r.line("なし")
		r.blank()
	} else {
		r.table([]string{"タスク", "理由"}, rows)
	}

	r.heading(3, "欠測の一覧")
	rows = nil
	for _, e := range items(root["missing"]) {
		m := obj(e)
		rows = append(rows, []string{escape(word(m["field"])), escape(word(m["reason"])), cell(m["task"]), cell(m["event_id"])})
	}
	if rows == nil {
		r.line("なし")
		r.blank()
	} else {
		r.table([]string{"項目", "理由", "タスク", "出来事 ID"}, rows)
	}
}

// section writes the heading of a table and the counts of what is missing, unclassified and excluded above it, and then
// either the reason that the table is not given or the table itself.
func (r *renderer) section(title string, t map[string]any, body func()) {
	r.heading(2, title)
	g := obj(t["gaps"])
	r.line("欠測 %s 件・未分類 %s 件・除外 %s 件", count(g["missing"]), count(g["unclassified"]), count(g["excluded"]))
	r.blank()
	if word(t["status"]) == "not_shown" {
		r.line("出さなかった理由: %s", reasonText(t["reason"]))
		r.blank()
		return
	}
	body()
}

func share(c map[string]any) string {
	if ratio, ok := c["share"].(float64); ok {
		return count(c["count"]) + "(" + percent(ratio) + ")"
	}
	return count(c["count"]) + "(割合なし: " + escape(word(obj(c["share"])["reason"])) + ")"
}

func (r *renderer) stages(t map[string]any) {
	r.section("工程別の件数", t, func() {
		headers := []string{"工程"}
		causeKeys := []string{"review_rejection", "ci_failure", "escalation", "exception_intervention"}
		detectedKeys := []string{"review_rejection", "ci_failure", "escalation"}
		for _, key := range causeKeys {
			headers = append(headers, "原因として: "+columnLabels[key])
		}
		for _, key := range detectedKeys {
			headers = append(headers, "発覚として: "+columnLabels[key])
		}
		var rows [][]string
		rowsOf := obj(t["rows"])
		for _, stage := range []string{"task_description", "ai_review", "ci", "agent_implementation", "other"} {
			row := obj(rowsOf[stage])
			cells := []string{stageLabels[stage]}
			for _, key := range causeKeys {
				if cause := obj(row["cause"]); cause != nil {
					cells = append(cells, share(obj(cause[key])))
				} else {
					cells = append(cells, "-")
				}
			}
			for _, key := range detectedKeys {
				cells = append(cells, share(obj(obj(row["detected"])[key])))
			}
			rows = append(rows, cells)
		}
		r.table(headers, rows)
		e := obj(t["escalations"])
		r.line("エスカレーション: タスクごとの計上 %s 件、記録の実数 %s 件", count(e["counted_per_task"]), count(e["records"]))
		r.blank()
	})
}

func (r *renderer) cross(t map[string]any) {
	r.section("原因工程と発覚工程のクロス表", t, func() {
		var rows [][]string
		for _, c := range items(t["cells"]) {
			m := obj(c)
			rows = append(rows, []string{label(stageLabels, word(m["cause_stage"])), label(stageLabels, word(m["detected_stage"])), count(m["count"])})
		}
		r.table([]string{"原因工程", "発覚工程", "件数"}, rows)
	})
}

func (r *renderer) cannotDecide(t map[string]any) {
	r.section("判断できずの回", t, func() {
		r.line("判断できずの回: %s 件(レビュー差し戻しには数えない)", count(t["count"]))
		r.blank()
		var rows [][]string
		by := obj(t["by_cause_stage"])
		for _, stage := range []string{"task_description", "ai_review", "ci", "agent_implementation"} {
			rows = append(rows, []string{stageLabels[stage], share(obj(by[stage]))})
		}
		r.table([]string{"原因工程", "件数"}, rows)
	})
}

func kindRows(list any) [][]string {
	var rows [][]string
	for _, k := range items(list) {
		rows = append(rows, []string{escape(word(obj(k)["kind"])), count(obj(k)["count"])})
	}
	return rows
}

func (r *renderer) kinds(t map[string]any) {
	r.section("人手介入の種類別の件数", t, func() {
		for _, part := range []struct{ key, title string }{{"routine", "定常の介入"}, {"exception", "例外の介入"}} {
			r.line("**%s**", part.title)
			r.blank()
			if rows := kindRows(t[part.key]); rows == nil {
				r.line("なし")
				r.blank()
			} else {
				r.table([]string{"種類", "件数"}, rows)
			}
		}
	})
}

func (r *renderer) leadTime(t map[string]any) {
	r.section("リードタイム", t, func() {
		var rows [][]string
		for _, e := range items(t["tasks"]) {
			m := obj(e)
			value := "-"
			if seconds, ok := m["lead_time_seconds"].(float64); ok {
				value = duration(seconds)
			} else {
				value = cell(m["lead_time_seconds"])
			}
			rows = append(rows, []string{cell(m["task"]), value})
		}
		if rows == nil {
			r.line("リードタイムを計算したタスクはない")
			r.blank()
		} else {
			r.table([]string{"タスク", "issue 作成からマージまで"}, rows)
		}
		if median, ok := t["median_seconds"].(float64); ok {
			r.line("- 中央値: %s", duration(median))
		} else {
			r.line("- 中央値: 出さなかった。理由: %s", reasonText(obj(t["median_seconds"])["reason"]))
		}
		closed := obj(t["closed_unmerged"])
		r.line("- マージされずに閉じたタスク(計算から除外): %s 件", count(closed["count"]))
		for _, task := range items(closed["tasks"]) {
			r.line("  - %s", cell(task))
		}
		r.blank()
	})
}

func (r *renderer) reruns(t map[string]any) {
	r.section("CI の再実行で通った回", t, func() {
		var rows [][]string
		for _, e := range items(t["by_repository"]) {
			rows = append(rows, []string{escape(word(obj(e)["repository"])), count(obj(e)["count"])})
		}
		if rows == nil {
			r.line("なし")
			r.blank()
			return
		}
		r.table([]string{"リポジトリ", "件数"}, rows)
	})
}

func (r *renderer) postMerge(t map[string]any) {
	r.section("マージ後の修正の割合", t, func() {
		var rows [][]string
		for _, e := range items(t["rows"]) {
			m := obj(e)
			ratio := "-"
			if f, ok := m["ratio"].(float64); ok {
				ratio = percent(f)
			} else {
				ratio = "出さず(" + escape(word(obj(m["ratio"])["reason"])) + ")"
			}
			rows = append(rows, []string{
				label(methodLabels, word(m["method"])), cell(m["category"]),
				count(m["merged"]), count(m["observing"]), count(m["n"]), count(m["fixed"]), ratio,
			})
		}
		if rows == nil {
			r.line("なし")
			r.blank()
			return
		}
		r.table([]string{"マージの方法", "区分", "マージ済み", "観測中", "n(分母)", "修正あり", "割合"}, rows)
	})
}

// merges writes the merge of each merged task, so that each count of the share of fixes after a merge can be followed to
// its tasks and their fixes. Nothing is written when no task has a merge.
func (r *renderer) merges(tasks []any) {
	var rows [][]string
	for _, e := range tasks {
		task := obj(e)
		m := obj(task["merge"])
		if m == nil {
			continue
		}
		after := obj(m["post_merge"])
		state := cell(after["state"])
		if name, ok := after["state"].(string); ok {
			state = label(postMergeLabels, name)
		}
		var fixes []string
		for _, f := range items(after["fixes"]) {
			fix := obj(f)
			fixes = append(fixes, fmt.Sprintf("[%s](%s) %s", escape(word(fix["source"])), linkTarget(word(fix["url"])), cell(fix["started_at"])))
		}
		list := strings.Join(fixes, "、")
		if list == "" {
			list = "-"
		}
		rows = append(rows, []string{cell(task["ref"]), label(methodLabels, word(m["method"])), cell(m["category"]), cell(m["rules_commit"]), state, list})
	}
	if rows == nil {
		return
	}
	r.heading(3, "マージしたタスクと修正")
	r.table([]string{"タスク", "マージの方法", "区分", "区分の規則の commit", "マージ後の状態", "修正(着手)"}, rows)
}

func (r *renderer) comparisons(t map[string]any) {
	r.section("改善の前後比較", t, func() {
		list := items(t["improvements"])
		if len(list) == 0 {
			r.line("改善の記録はない")
			r.blank()
		}
		for _, entry := range list {
			r.improvement(obj(entry))
		}
		r.heading(3, "期間が重なる改善(効果を切り分けられない)")
		groups := items(t["overlapping"])
		if len(groups) == 0 {
			r.line("なし")
			r.blank()
		}
		for _, group := range groups {
			// An id is the first thing of this line, so it is written as code: nothing in it can start a block (a heading, a
			// list, a quotation, a break, a fence, code by indent) after the mark of the list.
			var ids []string
			for _, id := range items(obj(group)["improvement_ids"]) {
				ids = append(ids, code(word(id)))
			}
			r.line("- %s", strings.Join(ids, "・"))
		}
		r.blank()
	})
}

func (r *renderer) improvement(m map[string]any) {
	// The id is at the end of the heading, so it is written as code: a text that ends in # would end the heading there.
	r.heading(3, "改善 "+code(word(m["improvement_id"])))
	g := obj(m["gaps"])
	r.line("- 対象工程: %s", label(stageLabels, word(m["target_stage"])))
	r.line("- 効いた時刻: %s(%s)", cell(m["effective_at"]), label(sourceLabels, word(m["effective_at_source"])))
	r.line("- 欠測 %s 件・未分類 %s 件・除外 %s 件", count(g["missing"]), count(g["unclassified"]), count(g["excluded"]))
	r.line("- 前の側: n = %s、後の側: n = %s、またぎ: %s 件(どちらにも入れない)", count(obj(m["before"])["n"]), count(obj(m["after"])["n"]), count(obj(m["spanning"])["count"]))
	r.blank()
	comparison := obj(m["comparison"])
	if word(comparison["status"]) == "not_shown" {
		r.line("比較の表を出さなかった。理由: %s", reasonText(comparison["reason"]))
		r.blank()
	} else {
		var rows [][]string
		for _, part := range []struct{ key, title string }{{"cause", "原因として"}, {"detected", "発覚として"}} {
			for _, column := range []string{"review_rejection", "ci_failure", "escalation", "exception_intervention"} {
				before := obj(obj(obj(comparison["before"])[part.key])[column])
				after := obj(obj(obj(comparison["after"])[part.key])[column])
				if before == nil || after == nil {
					continue
				}
				rows = append(rows, []string{part.title + ": " + columnLabels[column], valuePerTask(before), valuePerTask(after)})
			}
		}
		r.table([]string{"対象工程の件数", "前(件数・1 タスクあたり)", "後(件数・1 タスクあたり)"}, rows)
	}
	// The tasks of both sides and the spanning ones are listed whether the values are given or not, so that each count can be
	// followed to its tasks.
	for _, part := range []struct{ key, title string }{{"before", "前の側のタスク"}, {"after", "後の側のタスク"}, {"spanning", "またぎのタスク"}} {
		r.line("**%s**", part.title)
		r.blank()
		tasks := items(obj(m[part.key])["tasks"])
		if len(tasks) == 0 {
			r.line("なし")
		}
		for _, task := range tasks {
			r.line("- %s", cell(task))
		}
		r.blank()
	}
}

func valuePerTask(v map[string]any) string {
	perTask, _ := v["per_task"].(float64)
	return count(v["count"]) + " 件・" + strconv.FormatFloat(math.Round(perTask*1000)/1000, 'f', -1, 64)
}

// stageCell writes a stage by its name in Japanese; a value that is not a stage (a missing or unclassified one) as cell does.
func stageCell(value any) string {
	if stage, ok := value.(string); ok {
		return label(stageLabels, stage)
	}
	return cell(value)
}

func (r *renderer) events(list []any) {
	r.heading(2, "出来事の一覧")
	if len(list) == 0 {
		r.line("なし")
		return
	}
	var rows [][]string
	for _, e := range list {
		m := obj(e)
		detail := []string{}
		for _, key := range []string{"kind", "record_id"} {
			if v, ok := m[key]; ok {
				detail = append(detail, key+" "+cell(v))
			}
		}
		rows = append(rows, []string{
			escape(word(m["event_id"])), label(eventLabels, word(m["type"])), cell(m["task"]), cell(m["time"]),
			stageCell(m["cause_stage"]), stageCell(m["detected_stage"]), strings.Join(detail, " ・ "),
		})
	}
	r.table([]string{"出来事 ID", "種類", "タスク", "時刻", "原因工程", "発覚工程", "備考"}, rows)
}

func (r *renderer) tasks(list []any) {
	r.heading(2, "タスクの一覧")
	if len(list) == 0 {
		r.line("なし")
		return
	}
	var rows [][]string
	for _, e := range list {
		m := obj(e)
		rows = append(rows, []string{cell(m["ref"]), escape(word(m["state"])), cell(m["created_at"]), cell(m["merged_at"]), cell(m["closed_at"])})
	}
	r.table([]string{"タスク", "状態", "着手", "マージ", "閉じた"}, rows)
}
