# calil-cli

カーリル図書館APIの非公式CLI

## はじめに

```sh
go build -o bin/ ./cmd/calil
./bin/calil --help
```

[APIダッシュボード](https://calil.jp/api/dashboard/)で自分のAPIキーを取得します。
環境変数 `CALIL_API_KEY` として設定してください。

```sh
export CALIL_API_KEY="YOUR_API_KEY"
```

## 図書館を探す

`libraries` で図書館の一覧を取得します。

```sh
./bin/calil libraries --pref 東京都 --city 千代田区
```

| オプション | 説明 |
| --- | --- |
| `--pref` | 都道府県 |
| `--city` | 市区町村
| `--system` | システムID |
| `--geocode` | 経度,緯度
| `--limit` | 最大取得件数

`--pref`、`--system`、`--geocode` のいずれかが必要です。

### レスポンス

図書館の一覧をトップレベルのJSON配列で返します。該当する図書館がなければ `[]` を返します。

| 項目 | 型 | 説明 |
| --- | --- | --- |
| `name` | 文字列 | 図書館名 |
| `systemid` | 文字列 | 図書館システムID
| `address` | 文字列 | 住所
| `url` | 文字列 | カーリルへのリンク |

```json
[
  {
    "name": "国立国会図書館東京本館",
    "systemid": "Tokyo_NDL",
    "address": "東京都千代田区永田町1-10-1",
    "url": "https://calil.jp/library/search?k=%E6%9D%B1%E4%BA%AC%E6%9C%AC%E9%A4%A8&s=Tokyo_NDL"
  }
]
```

## ISBNで蔵書・貸出状況を調べる

```sh
./bin/calil search 9784101010014 --pref 東京都 --city 千代田区
```

```sh
./bin/calil search 9784101010014 --system SYSTEM_ID
```

| オプション | 説明 |
| --- | --- |
| `--pref` | 都道府県 |
| `--city` | 市区町村
| `--system` | 図書館システムID
| `--timeout` | 検索の待ち時間。デフォルトは90秒で、`2m` のように指定 |

検索対象には `--pref` と `--system` のどちらか一方を指定します。

### レスポンス

| 項目 | 型 | 説明 |
| --- | --- | --- |
| `isbn` | 文字列 | 検索したISBN
| `results` | オブジェクトの配列 | 検索結果
| `results[].name` | 文字列 | 図書館名
| `results[].systemid` | 文字列 | 図書館システムID |
| `results[].status` | 文字列 | 貸出状況
| `results[].url` | 文字列 | カーリルへのリンク
| `results[].reserve_url` | 文字列 | 予約ページのURL
| `failed_systems` | 文字列の配列 | 検索に失敗した図書館のシステムID
## 出力する項目を選ぶ

`--fields` に項目名をカンマ区切りで指定すると、一覧や検索結果の各行を絞れます。

```sh
./bin/calil libraries --pref 東京都 --city 千代田区 --fields name,systemid,url
./bin/calil search 9784101010014 --pref 東京都 --city 千代田区 --fields name,status,url
```

| コマンド | 指定できる項目 |
| --- | --- |
| `libraries` | `name`、`systemid`、`address`、`url` |
| `search` | `name`、`systemid`、`status`、`url`、`reserve_url` |
