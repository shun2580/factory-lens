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

- 原因工程の分類が必要な出来事: 8 件
- 未分類: 1 件
- 未分類の割合: 12.5%
- 未分類の割合が閾値を超えたか: 超えていない
- 除外したタスク: 2 件
- 欠測の記録: 4 件

### 除外したタスク

| タスク | 理由 |
| --- | --- |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | multiple\_pull\_requests |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | spans\_period\_start |

### 欠測の一覧

| 項目 | 理由 | タスク | 出来事 ID |
| --- | --- | --- | --- |
| detected\_stage | no\_stage\_field | [example/alpha#2](https://github.com/example/alpha/issues/2) | ev-09 |
| time | no\_record | [example/alpha#2](https://github.com/example/alpha/issues/2) | ev-09 |
| merged\_at | unknown\_value | [example/alpha#2](https://github.com/example/alpha/issues/2) | - |
| task | no\_task\_field | 欠測(no\_task\_field) | ev-10 |

## 工程別の件数

欠測 2 件・未分類 1 件・除外 2 件

| 工程 | 原因として: レビュー差し戻し | 原因として: CI の失敗 | 原因として: エスカレーション | 原因として: 例外の介入 | 発覚として: レビュー差し戻し | 発覚として: CI の失敗 | 発覚として: エスカレーション |
| --- | --- | --- | --- | --- | --- | --- | --- |
| タスクの記述 | 5(100.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) |
| AI レビュー | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 6(100.0%) | 0(割合なし: no\_events) | 0(0.0%) |
| CI | 0(0.0%) | 0(割合なし: no\_events) | 2(100.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 1(100.0%) |
| エージェントの実装 | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) |
| その他 | - | - | - | - | 0(0.0%) | 0(割合なし: no\_events) | 0(0.0%) |

エスカレーション: タスクごとの計上 2 件、記録の実数 2 件

## 原因工程と発覚工程のクロス表

欠測 1 件・未分類 1 件・除外 2 件

| 原因工程 | 発覚工程 | 件数 |
| --- | --- | --- |
| タスクの記述 | AI レビュー | 5 |
| CI | CI | 1 |

## 判断できずの回

欠測 0 件・未分類 1 件・除外 2 件

判断できずの回: 0 件(レビュー差し戻しには数えない)

| 原因工程 | 件数 |
| --- | --- |
| タスクの記述 | 0(割合なし: no\_events) |
| AI レビュー | 0(割合なし: no\_events) |
| CI | 0(割合なし: no\_events) |
| エージェントの実装 | 0(割合なし: no\_events) |

## 人手介入の種類別の件数

欠測 0 件・未分類 0 件・除外 2 件

**定常の介入**

| 種類 | 件数 |
| --- | --- |
| merge | 1 |
| task\_approval | 1 |

**例外の介入**

なし

## リードタイム

欠測 1 件・未分類 0 件・除外 2 件

| タスク | issue 作成からマージまで |
| --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 30 時間 0 分(108000 秒) |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 欠測(unknown\_value) |

- 中央値: 30 時間 0 分(108000 秒)
- マージされずに閉じたタスク(計算から除外): 1 件
  - [example/alpha#5](https://github.com/example/alpha/issues/5)

## CI の再実行で通った回

欠測 0 件・未分類 0 件・除外 2 件

なし

## マージ後の修正の割合

欠測 1 件・未分類 0 件・除外 2 件

| マージの方法 | 区分 | マージ済み | 観測中 | n(分母) | 修正あり | 割合 |
| --- | --- | --- | --- | --- | --- | --- |
| 人のマージ | docs | 1 | 0 | 1 | 0 | 出さず(n\_below\_threshold) |

### マージしたタスクと修正

| タスク | マージの方法 | 区分 | 区分の規則の commit | マージ後の状態 | 修正(着手) |
| --- | --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 人のマージ | 区分外 | 0000000000000000000000000000000000000000 | 欠測(unknown\_value) | - |

## 改善の前後比較

欠測 3 件・未分類 1 件・除外 2 件

出さなかった理由: 表に載せるデータがない(no\_data)

## 出来事の一覧

| 出来事 ID | 種類 | タスク | 時刻 | 原因工程 | 発覚工程 | 備考 |
| --- | --- | --- | --- | --- | --- | --- |
| ev-01 | 定常の介入 | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-02 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 11:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-03 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 12:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-04 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 13:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-05 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 14:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-06 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 15:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-07 | 定常の介入 | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-02 15:00:00 +09:00 | - | - | kind merge |
| ev-08 | レビュー差し戻し | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-02 11:00:00 +09:00 | 未分類 | AI レビュー |  |
| ev-09 | エスカレーション | [example/alpha#2](https://github.com/example/alpha/issues/2) | 欠測(no\_record) | CI | 欠測(no\_stage\_field) | record_id esc-1 |
| ev-10 | エスカレーション | 欠測(no\_task\_field) | 2026-01-03 09:00:00 +09:00 | CI | CI | record_id esc-2 |

## タスクの一覧

| タスク | 状態 | 着手 | マージ | 閉じた |
| --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | merged | 2026-01-01 09:00:00 +09:00 | 2026-01-02 15:00:00 +09:00 | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | merged | 2026-01-02 09:00:00 +09:00 | 欠測(unknown\_value) | - |
| [example/alpha#5](https://github.com/example/alpha/issues/5) | closed\_unmerged | 2026-01-04 09:00:00 +09:00 | - | 2026-01-05 09:00:00 +09:00 |

