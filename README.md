# calil-cli

カーリル図書館APIの非公式CLI

## はじめに

```sh
go build -o bin/ ./cmd/calil
./bin/calil --help
```

[APIダッシュボード](https://calil.jp/api/dashboard/)で自分のAPIキーを取得します。
一度登録すると、それ以降は環境変数を設定せずに使用できます。

```sh
./bin/calil config set api-key
```

標準入力の1行目からAPIキーを読み取ります。対話端末では入力内容が画面に表示される場合があるため、画面共有中などは注意してください。
登録時のAPI通信は行いません。再度実行すると保存済みのキーを更新します。

パイプ入力も利用できます（既に環境変数に設定済みのキーを保存する例）。

```sh
printf '%s\n' "$CALIL_API_KEY" | ./bin/calil config set api-key
```

```sh
./bin/calil config status        # 設定状況（キー自体は出力しない）
./bin/calil config unset api-key # 保存したキーを削除
```

`config status` のレスポンス例:

```json
{
  "api_key_configured": true,
  "source": "config"
}
```

`source` は `env`、`config`、`none` のいずれかです。
従来どおり環境変数 `CALIL_API_KEY` も使用できます。環境変数が空でなければ保存済みのキーより優先され、削除コマンドは環境変数には影響しません。

```sh
export CALIL_API_KEY="YOUR_API_KEY"
```

### 設定ファイル

Go の `os.UserConfigDir()` に従って `calil-cli/config.json` に保存します。

| OS | 標準の保存先 |
| --- | --- |
| macOS | `~/Library/Application Support/calil-cli/config.json` |
| Linux | `$XDG_CONFIG_HOME/calil-cli/config.json`（未設定時は `~/.config/calil-cli/config.json`） |
| Windows | `%AppData%\\calil-cli\\config.json` |

ファイルにはAPIキーを平文で保存します。macOS/Linuxではディレクトリを `0700`、ファイルを `0600` に設定し、Windowsではユーザーの設定ディレクトリのアクセス権に依存します。暗号化やキーチェーンは使用しません。設定ファイルを共有したりGitに追加したりしないでください（キーは利用者自身が取得・管理してください）。
設定ファイルが破損した場合は `config unset api-key` でリセットしてから再登録してください。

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
