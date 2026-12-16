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

- 原因工程の分類が必要な出来事: 9 件
- 未分類: 0 件
- 未分類の割合: 0.0%
- 未分類の割合が閾値を超えたか: 超えていない
- 除外したタスク: 0 件
- 欠測の記録: 0 件

### 除外したタスク

なし

### 欠測の一覧

なし

## 工程別の件数

欠測 0 件・未分類 0 件・除外 0 件

| 工程 | 原因として: レビュー差し戻し | 原因として: CI の失敗 | 原因として: エスカレーション | 原因として: 例外の介入 | 発覚として: レビュー差し戻し | 発覚として: CI の失敗 | 発覚として: エスカレーション |
| --- | --- | --- | --- | --- | --- | --- | --- |
| タスクの記述 | 1(50.0%) | 0(0.0%) | 2(66.7%) | 1(100.0%) | 0(0.0%) | 0(0.0%) | 0(0.0%) |
| AI レビュー | 0(0.0%) | 0(0.0%) | 0(0.0%) | 0(0.0%) | 2(100.0%) | 0(0.0%) | 0(0.0%) |
| CI | 0(0.0%) | 0(0.0%) | 1(33.3%) | 0(0.0%) | 0(0.0%) | 3(100.0%) | 0(0.0%) |
| エージェントの実装 | 1(50.0%) | 2(100.0%) | 0(0.0%) | 0(0.0%) | 0(0.0%) | 0(0.0%) | 2(66.7%) |
| その他 | - | - | - | - | 0(0.0%) | 0(0.0%) | 1(33.3%) |

エスカレーション: タスクごとの計上 3 件、記録の実数 2 件

## 原因工程と発覚工程のクロス表

欠測 0 件・未分類 0 件・除外 0 件

| 原因工程 | 発覚工程 | 件数 |
| --- | --- | --- |
| タスクの記述 | AI レビュー | 1 |
| タスクの記述 | エージェントの実装 | 2 |
| CI | その他 | 1 |
| エージェントの実装 | AI レビュー | 1 |
| エージェントの実装 | CI | 2 |

## 判断できずの回

欠測 0 件・未分類 0 件・除外 0 件

判断できずの回: 1 件(レビュー差し戻しには数えない)

| 原因工程 | 件数 |
| --- | --- |
| タスクの記述 | 1(100.0%) |
| AI レビュー | 0(0.0%) |
| CI | 0(0.0%) |
| エージェントの実装 | 0(0.0%) |

## 人手介入の種類別の件数

欠測 0 件・未分類 0 件・除外 0 件

**定常の介入**

| 種類 | 件数 |
| --- | --- |
| merge | 10 |
| task\_approval | 10 |

**例外の介入**

| 種類 | 件数 |
| --- | --- |
| additional\_instruction | 1 |

## リードタイム

欠測 0 件・未分類 0 件・除外 0 件

| タスク | issue 作成からマージまで |
| --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 30 時間 0 分(108000 秒) |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 30 時間 0 分(108000 秒) |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | 30 時間 0 分(108000 秒) |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | 30 時間 0 分(108000 秒) |
| [example/alpha#5](https://github.com/example/alpha/issues/5) | 30 時間 0 分(108000 秒) |
| [example/alpha#6](https://github.com/example/alpha/issues/6) | 30 時間 0 分(108000 秒) |
| [example/alpha#7](https://github.com/example/alpha/issues/7) | 30 時間 0 分(108000 秒) |
| [example/alpha#8](https://github.com/example/alpha/issues/8) | 30 時間 0 分(108000 秒) |
| [example/alpha#9](https://github.com/example/alpha/issues/9) | 30 時間 0 分(108000 秒) |
| [example/alpha#10](https://github.com/example/alpha/issues/10) | 30 時間 0 分(108000 秒) |

- 中央値: 30 時間 0 分(108000 秒)
- マージされずに閉じたタスク(計算から除外): 0 件

## CI の再実行で通った回

欠測 0 件・未分類 0 件・除外 0 件

| リポジトリ | 件数 |
| --- | --- |
| example/alpha | 1 |

## マージ後の修正の割合

欠測 0 件・未分類 0 件・除外 0 件

| マージの方法 | 区分 | マージ済み | 観測中 | n(分母) | 修正あり | 割合 |
| --- | --- | --- | --- | --- | --- | --- |
| 自動マージ | docs | 2 | 0 | 2 | 0 | 出さず(n\_below\_threshold) |
| 人のマージ | docs | 8 | 0 | 8 | 1 | 12.5% |

### マージしたタスクと修正

| タスク | マージの方法 | 区分 | 区分の規則の commit | マージ後の状態 | 修正(着手) |
| --- | --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正あり | [fix\_task](https://github.com/example/alpha/issues/8) 2026-01-12 09:00:00 +09:00 |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#5](https://github.com/example/alpha/issues/5) | 自動マージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#6](https://github.com/example/alpha/issues/6) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#7](https://github.com/example/alpha/issues/7) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#8](https://github.com/example/alpha/issues/8) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#9](https://github.com/example/alpha/issues/9) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#10](https://github.com/example/alpha/issues/10) | 自動マージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |

## 改善の前後比較

欠測 0 件・未分類 0 件・除外 0 件

### 改善 `IMP-1`

- 対象工程: タスクの記述
- 効いた時刻: 2026-01-15 09:00:00 +09:00(記録のとおり)
- 欠測 0 件・未分類 0 件・除外 0 件
- 前の側: n = 5、後の側: n = 5、またぎ: 0 件(どちらにも入れない)

| 対象工程の件数 | 前(件数・1 タスクあたり) | 後(件数・1 タスクあたり) |
| --- | --- | --- |
| 原因として: レビュー差し戻し | 1 件・0.2 | 0 件・0 |
| 原因として: CI の失敗 | 0 件・0 | 0 件・0 |
| 原因として: エスカレーション | 2 件・0.4 | 0 件・0 |
| 原因として: 例外の介入 | 1 件・0.2 | 0 件・0 |
| 発覚として: レビュー差し戻し | 0 件・0 | 0 件・0 |
| 発覚として: CI の失敗 | 0 件・0 | 0 件・0 |
| 発覚として: エスカレーション | 0 件・0 | 0 件・0 |

**前の側のタスク**

- [example/alpha#1](https://github.com/example/alpha/issues/1)
- [example/alpha#2](https://github.com/example/alpha/issues/2)
- [example/alpha#3](https://github.com/example/alpha/issues/3)
- [example/alpha#4](https://github.com/example/alpha/issues/4)
- [example/alpha#5](https://github.com/example/alpha/issues/5)

**後の側のタスク**

- [example/alpha#6](https://github.com/example/alpha/issues/6)
- [example/alpha#7](https://github.com/example/alpha/issues/7)
- [example/alpha#8](https://github.com/example/alpha/issues/8)
- [example/alpha#9](https://github.com/example/alpha/issues/9)
- [example/alpha#10](https://github.com/example/alpha/issues/10)

**またぎのタスク**

なし

### 期間が重なる改善(効果を切り分けられない)

なし

## 出来事の一覧

| 出来事 ID | 種類 | タスク | 時刻 | 原因工程 | 発覚工程 | 備考 |
| --- | --- | --- | --- | --- | --- | --- |
| ev-01 | 定常の介入 | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-02 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 11:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-03 | エスカレーション | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 12:00:00 +09:00 | タスクの記述 | エージェントの実装 | record_id esc-1 |
| ev-04 | 定常の介入 | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-02 15:00:00 +09:00 | - | - | kind merge |
| ev-05 | エスカレーション | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-01 12:00:00 +09:00 | タスクの記述 | エージェントの実装 | record_id esc-1 |
| ev-06 | 定常の介入 | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-02 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-07 | CI の失敗 | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-02 11:00:00 +09:00 | エージェントの実装 | CI |  |
| ev-08 | 再実行で通った回 | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-02 12:00:00 +09:00 | - | - |  |
| ev-09 | 定常の介入 | [example/alpha#2](https://github.com/example/alpha/issues/2) | 2026-01-03 15:00:00 +09:00 | - | - | kind merge |
| ev-10 | 定常の介入 | [example/alpha#3](https://github.com/example/alpha/issues/3) | 2026-01-03 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-11 | レビュー差し戻し | [example/alpha#3](https://github.com/example/alpha/issues/3) | 2026-01-03 11:00:00 +09:00 | エージェントの実装 | AI レビュー |  |
| ev-12 | 例外の介入 | [example/alpha#3](https://github.com/example/alpha/issues/3) | 2026-01-03 13:00:00 +09:00 | タスクの記述 | - | kind additional\_instruction |
| ev-13 | 定常の介入 | [example/alpha#3](https://github.com/example/alpha/issues/3) | 2026-01-04 15:00:00 +09:00 | - | - | kind merge |
| ev-14 | 定常の介入 | [example/alpha#4](https://github.com/example/alpha/issues/4) | 2026-01-04 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-15 | 判断できず | [example/alpha#4](https://github.com/example/alpha/issues/4) | 2026-01-04 11:00:00 +09:00 | タスクの記述 | AI レビュー |  |
| ev-16 | CI の失敗 | [example/alpha#4](https://github.com/example/alpha/issues/4) | 2026-01-04 12:00:00 +09:00 | エージェントの実装 | CI |  |
| ev-17 | 定常の介入 | [example/alpha#4](https://github.com/example/alpha/issues/4) | 2026-01-05 15:00:00 +09:00 | - | - | kind merge |
| ev-18 | 定常の介入 | [example/alpha#5](https://github.com/example/alpha/issues/5) | 2026-01-05 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-19 | 定常の介入 | [example/alpha#5](https://github.com/example/alpha/issues/5) | 2026-01-06 15:00:00 +09:00 | - | - | kind merge |
| ev-20 | 定常の介入 | [example/alpha#6](https://github.com/example/alpha/issues/6) | 2026-01-21 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-21 | エスカレーション | [example/alpha#6](https://github.com/example/alpha/issues/6) | 2026-01-21 12:00:00 +09:00 | CI | その他 | record_id esc-2 |
| ev-22 | 定常の介入 | [example/alpha#6](https://github.com/example/alpha/issues/6) | 2026-01-22 15:00:00 +09:00 | - | - | kind merge |
| ev-23 | 定常の介入 | [example/alpha#7](https://github.com/example/alpha/issues/7) | 2026-01-22 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-24 | CI の失敗 | [example/alpha#7](https://github.com/example/alpha/issues/7) | 2026-01-22 11:00:00 +09:00 | 分類不要 | CI |  |
| ev-25 | 定常の介入 | [example/alpha#7](https://github.com/example/alpha/issues/7) | 2026-01-23 15:00:00 +09:00 | - | - | kind merge |
| ev-26 | 定常の介入 | [example/alpha#8](https://github.com/example/alpha/issues/8) | 2026-01-23 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-27 | 定常の介入 | [example/alpha#8](https://github.com/example/alpha/issues/8) | 2026-01-24 15:00:00 +09:00 | - | - | kind merge |
| ev-28 | 定常の介入 | [example/alpha#9](https://github.com/example/alpha/issues/9) | 2026-01-24 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-29 | 定常の介入 | [example/alpha#9](https://github.com/example/alpha/issues/9) | 2026-01-25 15:00:00 +09:00 | - | - | kind merge |
| ev-30 | 定常の介入 | [example/alpha#10](https://github.com/example/alpha/issues/10) | 2026-01-25 10:00:00 +09:00 | - | - | kind task\_approval |
| ev-31 | 定常の介入 | [example/alpha#10](https://github.com/example/alpha/issues/10) | 2026-01-26 15:00:00 +09:00 | - | - | kind merge |

## タスクの一覧

| タスク | 状態 | 着手 | マージ | 閉じた |
| --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | merged | 2026-01-01 09:00:00 +09:00 | 2026-01-02 15:00:00 +09:00 | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | merged | 2026-01-02 09:00:00 +09:00 | 2026-01-03 15:00:00 +09:00 | - |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | merged | 2026-01-03 09:00:00 +09:00 | 2026-01-04 15:00:00 +09:00 | - |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | merged | 2026-01-04 09:00:00 +09:00 | 2026-01-05 15:00:00 +09:00 | - |
| [example/alpha#5](https://github.com/example/alpha/issues/5) | merged | 2026-01-05 09:00:00 +09:00 | 2026-01-06 15:00:00 +09:00 | - |
| [example/alpha#6](https://github.com/example/alpha/issues/6) | merged | 2026-01-21 09:00:00 +09:00 | 2026-01-22 15:00:00 +09:00 | - |
| [example/alpha#7](https://github.com/example/alpha/issues/7) | merged | 2026-01-22 09:00:00 +09:00 | 2026-01-23 15:00:00 +09:00 | - |
| [example/alpha#8](https://github.com/example/alpha/issues/8) | merged | 2026-01-23 09:00:00 +09:00 | 2026-01-24 15:00:00 +09:00 | - |
| [example/alpha#9](https://github.com/example/alpha/issues/9) | merged | 2026-01-24 09:00:00 +09:00 | 2026-01-25 15:00:00 +09:00 | - |
| [example/alpha#10](https://github.com/example/alpha/issues/10) | merged | 2026-01-25 09:00:00 +09:00 | 2026-01-26 15:00:00 +09:00 | - |

