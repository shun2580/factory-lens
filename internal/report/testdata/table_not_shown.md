# ファクトリー稼働ログ分析レポート

## 実行の条件

- 計測 JSON: `measurement.json`(schema_version 1)
- 手動分類台帳: `ledger.yaml`(schema_version 1)
- エスカレーション記録: `escalations.yaml`(schema_version 1)
- 改善記録: `improvements.yaml`(schema_version 1)
- ファクトリーの git 履歴: `factory-repository`
- 数え方の規則の版: `example-1`
- 閾値: 未分類の割合が 20% を超えたら比率を出さない。前後比較は各側 5 件以上のときだけ表にする
- 計測対象期間: 2026-01-01 09:00:00 +09:00 以降(終わりは決めない)
- マージ後の 30 日の観測の基準時刻: 2026-03-31 09:00:00 +09:00
- 時刻は日本時間で表示する(JSON は UTC)

## 分類と欠測・未分類・除外

- 原因工程の分類が必要な出来事: 2 件
- 未分類: 1 件
- 未分類の割合: 50.0%
- 未分類の割合が閾値を超えたか: 超えた
- 除外したタスク: 0 件
- 欠測の記録: 0 件

### 除外したタスク

なし

### 欠測の一覧

なし

## 工程別の件数

欠測 0 件・未分類 1 件・除外 0 件

| 工程 | 原因として: レビュー差し戻し | 原因として: CI の失敗 | 原因として: エスカレーション | 原因として: 例外の介入 | 発覚として: レビュー差し戻し | 発覚として: CI の失敗 | 発覚として: エスカレーション |
| --- | --- | --- | --- | --- | --- | --- | --- |
| タスクの記述 | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) |
| AI レビュー | 1(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 2(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) |
| CI | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) |
| エージェントの実装 | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) |
| その他 | - | - | - | - | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) | 0(割合なし: unclassified\_over\_threshold) |

エスカレーション: タスクごとの計上 0 件、記録の実数 0 件

## 原因工程と発覚工程のクロス表

欠測 0 件・未分類 1 件・除外 0 件

| 原因工程 | 発覚工程 | 件数 |
| --- | --- | --- |
| AI レビュー | AI レビュー | 1 |

## 判断できずの回

欠測 0 件・未分類 1 件・除外 0 件

判断できずの回: 0 件(レビュー差し戻しには数えない)

| 原因工程 | 件数 |
| --- | --- |
| タスクの記述 | 0(割合なし: unclassified\_over\_threshold) |
| AI レビュー | 0(割合なし: unclassified\_over\_threshold) |
| CI | 0(割合なし: unclassified\_over\_threshold) |
| エージェントの実装 | 0(割合なし: unclassified\_over\_threshold) |

## 人手介入の種類別の件数

欠測 0 件・未分類 0 件・除外 0 件

**定常の介入**

なし

**例外の介入**

なし

## リードタイム

欠測 0 件・未分類 0 件・除外 0 件

| タスク | issue 作成からマージまで |
| --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 30 時間 0 分(108000 秒) |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 30 時間 0 分(108000 秒) |

- 中央値: 30 時間 0 分(108000 秒)
- マージされずに閉じたタスク(計算から除外): 0 件

## CI の再実行で通った回

欠測 0 件・未分類 0 件・除外 0 件

なし

## マージ後の修正の割合

欠測 0 件・未分類 0 件・除外 0 件

| マージの方法 | 区分 | マージ済み | 観測中 | n(分母) | 修正あり | 割合 |
| --- | --- | --- | --- | --- | --- | --- |
| 人のマージ | docs | 2 | 1 | 1 | 0 | 出さず(n\_below\_threshold) |

### マージしたタスクと修正

| タスク | マージの方法 | 区分 | 区分の規則の commit | マージ後の状態 | 修正(着手) |
| --- | --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 観測中 | - |

## 改善の前後比較

欠測 0 件・未分類 1 件・除外 0 件

出さなかった理由: 表に載せるデータがない(no\_data)

## 出来事の一覧

| 出来事 ID | 種類 | タスク | 時刻 | 原因工程 | 発覚工程 | 備考 |
| --- | --- | --- | --- | --- | --- | --- |
| ev-01 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 11:00:00 +09:00 | 未分類 | AI レビュー |  |
| ev-02 | レビュー差し戻し | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-03-21 11:00:00 +09:00 | AI レビュー | AI レビュー |  |

## タスクの一覧

| タスク | 状態 | 着手 | マージ | 閉じた |
| --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | merged | 2026-01-01 09:00:00 +09:00 | 2026-01-02 15:00:00 +09:00 | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | merged | 2026-03-21 09:00:00 +09:00 | 2026-03-22 15:00:00 +09:00 | - |

