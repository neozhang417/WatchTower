module watchtower.local/server

go 1.22

require (
	github.com/go-sql-driver/mysql v1.9.3
	watchtower.local/sdk v0.0.0
)

require filippo.io/edwards25519 v1.1.0 // indirect

replace watchtower.local/sdk => ../sdk
