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

- 原因工程の分類が必要な出来事: 1 件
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
| タスクの記述 | 1(100.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) |
| AI レビュー | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 1(100.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) |
| CI | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) |
| エージェントの実装 | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(割合なし: no\_events) | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) |
| その他 | - | - | - | - | 0(0.0%) | 0(割合なし: no\_events) | 0(割合なし: no\_events) |

エスカレーション: タスクごとの計上 0 件、記録の実数 0 件

## 原因工程と発覚工程のクロス表

欠測 0 件・未分類 0 件・除外 0 件

| 原因工程 | 発覚工程 | 件数 |
| --- | --- | --- |
| タスクの記述 | AI レビュー | 1 |

## 判断できずの回

欠測 0 件・未分類 0 件・除外 0 件

判断できずの回: 0 件(レビュー差し戻しには数えない)

| 原因工程 | 件数 |
| --- | --- |
| タスクの記述 | 0(割合なし: no\_events) |
| AI レビュー | 0(割合なし: no\_events) |
| CI | 0(割合なし: no\_events) |
| エージェントの実装 | 0(割合なし: no\_events) |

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
| [example/alpha#3](https://github.com/example/alpha/issues/3) | 78 時間 0 分(280800 秒) |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | 30 時間 0 分(108000 秒) |

- 中央値: 30 時間 0 分(108000 秒)
- マージされずに閉じたタスク(計算から除外): 0 件

## CI の再実行で通った回

欠測 0 件・未分類 0 件・除外 0 件

なし

## マージ後の修正の割合

欠測 0 件・未分類 0 件・除外 0 件

| マージの方法 | 区分 | マージ済み | 観測中 | n(分母) | 修正あり | 割合 |
| --- | --- | --- | --- | --- | --- | --- |
| 人のマージ | docs | 4 | 0 | 4 | 0 | 出さず(n\_below\_threshold) |

### マージしたタスクと修正

| タスク | マージの方法 | 区分 | 区分の規則の commit | マージ後の状態 | 修正(着手) |
| --- | --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | 人のマージ | docs | 0000000000000000000000000000000000000000 | 修正なし | - |

## 改善の前後比較

欠測 0 件・未分類 0 件・除外 0 件

### 改善 `IMP-1`

- 対象工程: タスクの記述
- 効いた時刻: 2026-01-10 09:00:00 +09:00(代用(その改善 ID を持つ最後の commit の時刻))
- 欠測 0 件・未分類 0 件・除外 0 件
- 前の側: n = 2、後の側: n = 1、またぎ: 1 件(どちらにも入れない)

比較の表を出さなかった。理由: 件数が閾値に満たない(n\_below\_threshold)

**前の側のタスク**

- [example/alpha#1](https://github.com/example/alpha/issues/1)
- [example/alpha#2](https://github.com/example/alpha/issues/2)

**後の側のタスク**

- [example/alpha#4](https://github.com/example/alpha/issues/4)

**またぎのタスク**

- [example/alpha#3](https://github.com/example/alpha/issues/3)

### 改善 `IMP-2`

- 対象工程: CI
- 効いた時刻: 2026-01-11 09:00:00 +09:00(記録のとおり)
- 欠測 0 件・未分類 0 件・除外 0 件
- 前の側: n = 2、後の側: n = 1、またぎ: 1 件(どちらにも入れない)

比較の表を出さなかった。理由: 件数が閾値に満たない(n\_below\_threshold)

**前の側のタスク**

- [example/alpha#1](https://github.com/example/alpha/issues/1)
- [example/alpha#2](https://github.com/example/alpha/issues/2)

**後の側のタスク**

- [example/alpha#4](https://github.com/example/alpha/issues/4)

**またぎのタスク**

- [example/alpha#3](https://github.com/example/alpha/issues/3)

### 期間が重なる改善(効果を切り分けられない)

- `IMP-1`・`IMP-2`

## 出来事の一覧

| 出来事 ID | 種類 | タスク | 時刻 | 原因工程 | 発覚工程 | 備考 |
| --- | --- | --- | --- | --- | --- | --- |
| ev-01 | レビュー差し戻し | [example/alpha#1](https://github.com/example/alpha/issues/1) | 2026-01-01 11:00:00 +09:00 | タスクの記述 | AI レビュー |  |

## タスクの一覧

| タスク | 状態 | 着手 | マージ | 閉じた |
| --- | --- | --- | --- | --- |
| [example/alpha#1](https://github.com/example/alpha/issues/1) | merged | 2026-01-01 09:00:00 +09:00 | 2026-01-02 15:00:00 +09:00 | - |
| [example/alpha#2](https://github.com/example/alpha/issues/2) | merged | 2026-01-03 09:00:00 +09:00 | 2026-01-04 15:00:00 +09:00 | - |
| [example/alpha#3](https://github.com/example/alpha/issues/3) | merged | 2026-01-09 09:00:00 +09:00 | 2026-01-12 15:00:00 +09:00 | - |
| [example/alpha#4](https://github.com/example/alpha/issues/4) | merged | 2026-01-20 09:00:00 +09:00 | 2026-01-21 15:00:00 +09:00 | - |

