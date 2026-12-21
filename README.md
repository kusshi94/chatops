# chatops

自宅のクラスタで動かす、Discord の ChatOps bot。
Gateway（外向きの WebSocket）につなぎ、スラッシュコマンドを受ける。クラスタの外から入る経路は要らない。

## コマンド

| コマンド | 内容 |
|---|---|
| `/review` | `REVIEW_REPOS` のリポジトリで、`REVIEW_LABEL` の付いた open な PR を古い順に一覧する |
| `/pr` | `REVIEW_REPOS` のリポジトリの PR を、更新が新しい順に一覧する（`gh pr list` の ChatOps 版） |
| `/issue` | `REVIEW_REPOS` のリポジトリの issue を、更新が新しい順に一覧する（`gh issue list` の ChatOps 版） |

`/pr` と `/issue` は、次の引数を取る。どれも省略できる。

| 引数 | 内容 |
|---|---|
| `repo` | 見るリポジトリ（`REVIEW_REPOS` から選ぶ）。省略するとすべて |
| `state` | `open`（既定）、`closed`、`all` |
| `limit` | 件数。既定は 10、上限は 25 |

リポジトリをまたぐときは、それぞれから最近の分を取り、まとめて新しい順に `limit` 件にする。
最後に、同じ条件の一覧を GitHub で開くリンク（リポジトリが 1 つならその一覧の画面、複数なら検索の画面）を付ける。

決めたギルド・チャンネル・ユーザーからしか受け付けない。
Discord 側の設定に頼らず、bot の中でも確かめる。

## 設定

すべて環境変数で渡す。

| 変数 | 内容 |
|---|---|
| `DISCORD_TOKEN` | bot のトークン |
| `DISCORD_GUILD_ID` | コマンドを登録して受け付けるギルド |
| `DISCORD_ALLOWED_CHANNEL_IDS` | 受け付けるチャンネル（カンマ区切り） |
| `DISCORD_ALLOWED_USER_IDS` | 受け付けるユーザー（カンマ区切り） |
| `GITHUB_APP_ID` | GitHub App の App ID |
| `GITHUB_INSTALLATION_ID` | GitHub App の Installation ID |
| `GITHUB_PRIVATE_KEY_FILE` | GitHub App の秘密鍵（PEM）のパス |
| `REVIEW_REPOS` | `/review`、`/pr`、`/issue` で見るリポジトリ（`owner/repo` のカンマ区切り）。`/pr` と `/issue` の選択肢になるので、25 個まで |
| `REVIEW_LABEL` | `/review` で見るラベル。既定は `Review plz` |

GitHub App の権限は Metadata: read、Pull requests: read、Issues: read だけ。
Issues: read は `/issue` で使う。無いと、`/issue` はリポジトリごとに「取得できませんでした」を返す。
書く操作（`workflow_dispatch` など）を足すときは、書ける App を別に作る。

## コマンドを足す

1. `internal/<名前>/` に、`command.Command`（名前、説明、引数、処理）を返す関数を書く。disgo の型は使わず、`internal/command` の型だけを使う
2. `cmd/chatops/main.go` の `commands` に足す

起動時に、`commands` の一覧がギルドに登録される。一覧から消したコマンドは Discord からも消える。

## 開発

```sh
go test ./...
```

`main` に push すると、GitHub Actions が [ko](https://ko.build) でイメージを作り、`ghcr.io/kusshi94/chatops` に `main` と `sha-<commit>` のタグで push する。
`v*` のタグを push すると、そのタグでも push する。

action を変えたら、`gh actions-lock` で `.github/workflows/actions.lock` を更新する。

## デプロイ

Kubernetes で動かす。
Gateway の bot を 2 つ動かすと二重に返事をするので、`replicas: 1` と `strategy: Recreate` にする。
